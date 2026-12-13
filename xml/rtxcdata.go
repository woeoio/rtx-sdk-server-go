package xml

import (
	stdxml "encoding/xml"
	"errors"
	"fmt"
	"html"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/woeoio/rtx-sdk-server-go/model"
)

// ParseMessageContent 解析 IRTXSAPIMessage.Content（完整 RTXCData XML）为领域消息。
//
// 分层要点：Key / Title / Mode / 正文 / 附件都在这里解析，不在 SDK 接入层。
// 因为每个应用的 Content 结构可能不同，解析是业务扩展点——上层可自行扩展或替换本函数。
//
// 真机数据格式见 _RtxSDK/数据格式/IM.md：外层 RTXCData 是一组 <Item Key=...>，
// 其中 Content 项内部是转义的 RTXMsg XML，<Txt> 是正文，<Obj> 下是 <File>/<Img>。
// 官方 XML 声明 encoding="GB2312"，但 go-ole 已把 BSTR 转成 UTF-8，这里去掉声明后按 UTF-8 解析。
func ParseMessageContent(content string) (*model.Message, error) {
	// RTX 客户端发送带附件的消息时，会在 <Txt> 正文里插入控制字符（真机抓到 U+0018=CAN
	// 作为文件名/正文分隔符）。encoding/xml 拒绝一切 C0 控制字符（除 TAB/LF/CR），
	// 会导致整段 RTXCData 解析失败、消息被静默丢弃。这里先剔除，再交给标准库。
	trimmed := stripXMLDecl(strings.TrimSpace(sanitizeXMLControls(content)))
	if trimmed == "" {
		return nil, errors.New("xml: Content 为空")
	}

	var doc rtxCDataDocument
	if err := stdxml.Unmarshal([]byte(trimmed), &doc); err != nil {
		return nil, fmt.Errorf("xml: 解析 RTXCData 失败: %w", err)
	}
	if doc.XMLName.Local != "" && doc.XMLName.Local != "RTXCData" {
		return nil, fmt.Errorf("xml: 根节点是 %q，期望 RTXCData", doc.XMLName.Local)
	}

	items := make(map[string]string, len(doc.Items))
	for _, item := range doc.Items {
		items[item.Key] = strings.TrimSpace(item.Value)
	}
	m := &model.Message{
		Key:          items["Key"],
		MsgType:      items["MsgType"],
		Title:        items["Title"],
		Initiator:    items["Initiator"],
		Sender:       items["Sender"],
		Receivers:    splitSemiList(items["Receivers"]),
		Content:      content, // 保留 SDK 原文，便于排查
		ImMessageID:  items["im_message_id"],
		DisGroupRecv: splitSemiList(items["DisGroupRecv"]),
	}
	m.Mode, _ = strconv.ParseInt(items["Mode"], 10, 64)
	m.DisGroupID, _ = strconv.ParseInt(items["DisGroupId"], 10, 64)
	if sec, err := strconv.ParseInt(items["TimeSent"], 10, 64); err == nil {
		m.TimeSent = time.Unix(sec, 0)
	}

	// encoding/xml 已把外层 &lt; 还原成 <。是否在解析内层 RTXMsg 前再 unescape 一次，
	// 必须分情况：正常解析时 stdxml 会正确解码正文里的 &lt;/&amp;，额外 unescape 会
	// 把正文的 &lt; 提前变成裸 <，破坏内层 XML（构造消息含 < > & 时必现）；
	// 只有内层 stdxml 失败、走正则兜底时，KEY 里的双重转义（&amp;gt; 等）才需要 unescape。
	inner := items["Content"]
	if inner != "" {
		var msg rtxMsgDocument
		if err := stdxml.Unmarshal([]byte(stripXMLDecl(inner)), &msg); err == nil {
			m.Text = msg.Content.Txt
			for _, node := range msg.Content.Obj.Files {
				m.Attachments = append(m.Attachments, attachmentFromNode(node, model.AttachmentFile))
			}
			for _, node := range msg.Content.Obj.Imgs {
				m.Attachments = append(m.Attachments, attachmentFromNode(node, model.AttachmentImg))
			}
		} else {
			// 容错：部分历史消息的 KEY 属性含未转义引号，XML 解析会失败，退到正则抽取；
			// 此时先 unescape 一次，兼容真机 KEY 的 &amp;gt; / &amp;lt; 双重转义。
			inner = html.UnescapeString(inner)
			m.Text = regexTxt.FindString(inner)
			m.Attachments = attachmentsByRegex(inner)
		}
	}
	return m, nil
}

// ParseUploadFileInfo 解析文件监控 OnFileUploaded 的 bstrUploadFileInfo 参数。
// 真机样例：
//
//	<?xml version="1.0" encoding="GB2312"?>
//	<UploadFileInfo FileID="..." FileKey="..." FileName="..." FileSize="1682"
//	  FileUploadTime="1775285204" FileSender="Dong" FileReceivers="hunter" />
func ParseUploadFileInfo(raw string) (*model.UploadedFile, error) {
	trimmed := stripXMLDecl(strings.TrimSpace(sanitizeXMLControls(raw)))
	if trimmed == "" {
		return nil, errors.New("xml: UploadFileInfo 为空")
	}
	var doc uploadedFileDocument
	if err := stdxml.Unmarshal([]byte(trimmed), &doc); err != nil {
		// 容错（2026-12-13 真机）：RTX 生成的 FileKey 常含未转义的 < 和 "，
		// 例如 FileKey="><4a#t|,6zHN$hk"、FileKey="<vM"'mgHXxOAHK<"，
		// encoding/xml 报 "unescaped < inside quoted string" 直接失败，导致
		// OnFileUploaded 事件被丢弃、DownloadFile 无从触发。改用按属性名顺序的
		// 自定义提取器（参照官方 VB6 示例 SubStr(xml,"FileKey=""",""" FileName")）。
		attrs, ok := parseUploadAttrsLoose(trimmed)
		if !ok {
			return nil, fmt.Errorf("xml: 解析 UploadFileInfo 失败: %w", err)
		}
		doc = attrs
	}
	if doc.XMLName.Local != "" && doc.XMLName.Local != "UploadFileInfo" {
		return nil, fmt.Errorf("xml: 根节点是 %q，期望 UploadFileInfo", doc.XMLName.Local)
	}
	if doc.FileID == "" {
		return nil, errors.New("xml: UploadFileInfo 缺少 FileID")
	}
	f := &model.UploadedFile{
		FileID:    doc.FileID,
		FileKey:   doc.FileKey,
		Name:      doc.FileName,
		Size:      parseSize(doc.FileSize),
		Sender:    doc.FileSender,
		Receivers: splitSemiList(doc.FileReceivers),
	}
	if sec, err := strconv.ParseInt(doc.FileUploadTime, 10, 64); err == nil {
		f.UploadTime = time.Unix(sec, 0)
	}
	return f, nil
}

// ---- 内部 XML 结构（只在本文件使用，不暴露到 API） ----

type rtxCDataDocument struct {
	XMLName stdxml.Name `xml:"RTXCData"`
	Items   []struct {
		Key   string `xml:"Key,attr"`
		Type  string `xml:"Type,attr"`
		Value string `xml:",chardata"`
	} `xml:"Item"`
}

type rtxMsgDocument struct {
	XMLName stdxml.Name `xml:"RTXMsg"`
	Content struct {
		Txt string `xml:"Txt"`
		Obj struct {
			Files []attachmentNode `xml:"File"`
			Imgs  []attachmentNode `xml:"Img"`
		} `xml:"Obj"`
	} `xml:"Content"`
}

type attachmentNode struct {
	Hash     string `xml:"Hash,attr"`
	FileName string `xml:"FileName,attr"`
	FileSize string `xml:"FileSize,attr"`
	FID      string `xml:"FID,attr"`
	Key      string `xml:"KEY,attr"`
	FSIP     string `xml:"FSIP,attr"`
	FSP      string `xml:"FSP,attr"`
	FSDomain string `xml:"FSDomain,attr"`
}

type uploadedFileDocument struct {
	XMLName        stdxml.Name `xml:"UploadFileInfo"`
	FileID         string      `xml:"FileID,attr"`
	FileKey        string      `xml:"FileKey,attr"`
	FileName       string      `xml:"FileName,attr"`
	FileSize       string      `xml:"FileSize,attr"`
	FileUploadTime string      `xml:"FileUploadTime,attr"`
	FileSender     string      `xml:"FileSender,attr"`
	FileReceivers  string      `xml:"FileReceivers,attr"`
}

// uploadAttrOrder 是 RTX OnFileUploaded 的 UploadFileInfo 属性固定顺序。
// 容错解析依赖这个顺序：某属性的值里可能含未转义的 " 和 <，只有靠
// “下一个属性名的起始标记” 才能确定该值真正的结束位置。
var uploadAttrOrder = []string{
	"FileID", "FileKey", "FileName", "FileSize",
	"FileUploadTime", "FileSender", "FileReceivers",
}

// parseUploadAttrsLoose 在标准 XML 解析失败时兜底，按属性顺序逐个提取。
//
// 与正则 `([A-Za-z_]+)="([^"]*)"` 不同：FileKey 真机值含裸 "（如 <vM"'mgHXxOAHK<），
// 简单正则会把它截断成 <vM。这里对每个属性用 “Name=" 定位起点、用下一个属性的
// ` "NextName="` 作为唯一终止标记（最后一个属性用 `" />` / `"/>`），因此值内即使
// 出现裸 " / < / > / | 等字符也能完整保留。参照官方 VB6 示例
// ToolsStr.SubStr(xml, "FileKey=""", """ FileName")。
func parseUploadAttrsLoose(trimmed string) (uploadedFileDocument, bool) {
	var d uploadedFileDocument
	if !strings.Contains(trimmed, "UploadFileInfo") {
		return d, false
	}
	values := make(map[string]string, len(uploadAttrOrder))
	for i, name := range uploadAttrOrder {
		startMark := name + `="`
		pos := strings.Index(trimmed, startMark)
		if pos < 0 {
			// FileUploadTime/FileSender/FileReceivers 允许缺省，前面 4 个必须有。
			if i >= 4 {
				continue
			}
			return d, false
		}
		start := pos + len(startMark)
		end := len(trimmed)
		if i+1 < len(uploadAttrOrder) {
			nextMark := `" ` + uploadAttrOrder[i+1] + `="`
			if np := strings.Index(trimmed[start:], nextMark); np >= 0 {
				end = start + np // 保留结束引号给下一个属性，值到 nextMark 的引号前
			}
		} else {
			// 最后一个属性：终止于 "/>" 或 ">" 前的引号。
			if np := strings.Index(trimmed[start:], `"`); np >= 0 {
				end = start + np
			}
		}
		values[name] = trimmed[start:end]
	}
	d.FileID = values["FileID"]
	d.FileKey = values["FileKey"]
	d.FileName = values["FileName"]
	d.FileSize = values["FileSize"]
	d.FileUploadTime = values["FileUploadTime"]
	d.FileSender = values["FileSender"]
	d.FileReceivers = values["FileReceivers"]
	if d.FileID == "" {
		return d, false
	}
	return d, true
}

var (
	regexTxt     = regexp.MustCompile(`(?s)<Txt>(.*?)</Txt>`)
	regexAttach  = regexp.MustCompile(`(?s)<(File|Img)\b([^>]*)>`)
	regexAttr    = regexp.MustCompile(`([A-Za-z_]+)\s*=\s*"([^"]*)"`)
	regexXMLDecl = regexp.MustCompile(`(?s)<\?xml[^>]*\?>`)
)

func stripXMLDecl(s string) string {
	return strings.TrimSpace(regexXMLDecl.ReplaceAllString(s, ""))
}

// sanitizeXMLControls 剔除 XML 1.0 不允许的 C0 控制字符，仅保留 TAB(0x09)/LF(0x0A)/CR(0x0D)。
// 真机证据：RTX 客户端发带附件消息时 <Txt> 里夹带 U+0018(CAN)，
// encoding/xml 会据此判定整份文档非法（invalid character entity / control character），
// 导致 app.handleRaw 解析失败。控制字符只出现在正文展示位，剔除不影响 Key/FID 等结构字段。
func sanitizeXMLControls(s string) string {
	return strings.Map(func(r rune) rune {
		if r < 0x20 && r != '\t' && r != '\n' && r != '\r' {
			return -1
		}
		return r
	}, s)
}

// splitSemiList 把 "a;b;c;" 拆成去空的字符串列表。
func splitSemiList(s string) []string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	parts := strings.Split(s, ";")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func parseSize(s string) int64 {
	n, _ := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	return n
}

func attachmentFromNode(n attachmentNode, kind model.AttachmentKind) model.Attachment {
	return model.Attachment{
		FID:      n.FID,
		Key:      html.UnescapeString(n.Key),
		Name:     html.UnescapeString(n.FileName),
		Size:     parseSize(n.FileSize),
		FSP:      n.FSP,
		FSDomain: n.FSDomain,
		FSIP:     n.FSIP,
		Hash:     n.Hash,
		Kind:     kind,
	}
}

func attachmentsByRegex(inner string) []model.Attachment {
	var out []model.Attachment
	for _, match := range regexAttach.FindAllStringSubmatch(inner, -1) {
		attrs := make(map[string]string)
		for _, kv := range regexAttr.FindAllStringSubmatch(match[2], -1) {
			attrs[kv[1]] = html.UnescapeString(kv[2])
		}
		kind := model.AttachmentFile
		if match[1] == "Img" {
			kind = model.AttachmentImg
		}
		out = append(out, model.Attachment{
			FID:      attrs["FID"],
			Key:      attrs["KEY"],
			Name:     attrs["FileName"],
			Size:     parseSize(attrs["FileSize"]),
			FSP:      attrs["FSP"],
			FSDomain: attrs["FSDomain"],
			FSIP:     attrs["FSIP"],
			Hash:     attrs["Hash"],
			Kind:     kind,
		})
	}
	return out
}
