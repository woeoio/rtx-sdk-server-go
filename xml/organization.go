package xml

import (
	stdxml "encoding/xml"
	"fmt"
	"strconv"
	"strings"

	"github.com/woeoio/rtx-sdk-server-go/model"
)

// 组织域 XML 字串解析，对应官方"XML字串说明"章节。
// 官方样例只给 Name 属性，其余字段留待真机扩展；解析失败返回 error，不 panic。

type nameItem struct {
	Name string `xml:"Name,attr"`
}

type userListDoc struct {
	Users []nameItem `xml:"User"`
}

type deptListDoc struct {
	Departments []nameItem `xml:"Department"`
}

type idListDoc struct {
	IDs []string `xml:"ID"`
}

// ParseUserList 解析 <Users><User Name="aleck"/></Users>。
func ParseUserList(raw string) ([]model.User, error) {
	trimmed := stripXMLDecl(strings.TrimSpace(raw))
	if trimmed == "" {
		return nil, nil
	}
	var doc userListDoc
	if err := stdxml.Unmarshal([]byte(trimmed), &doc); err != nil {
		return nil, fmt.Errorf("xml: 解析 UserList 失败: %w", err)
	}
	out := make([]model.User, 0, len(doc.Users))
	for _, u := range doc.Users {
		out = append(out, model.User{Name: strings.TrimSpace(u.Name)})
	}
	return out, nil
}

// ParseDeptList 解析 <Departments><Department Name="程序组"/></Departments>。
func ParseDeptList(raw string) ([]model.Dept, error) {
	trimmed := stripXMLDecl(strings.TrimSpace(raw))
	if trimmed == "" {
		return nil, nil
	}
	var doc deptListDoc
	if err := stdxml.Unmarshal([]byte(trimmed), &doc); err != nil {
		return nil, fmt.Errorf("xml: 解析 DeptList 失败: %w", err)
	}
	out := make([]model.Dept, 0, len(doc.Departments))
	for _, d := range doc.Departments {
		out = append(out, model.Dept{Name: strings.TrimSpace(d.Name)})
	}
	return out, nil
}

// ParseIDList 兼容 <IDs><ID>123</ID></IDs> 与 "1;2;3;" 两种返回形态。
func ParseIDList(raw string) ([]int64, error) {
	trimmed := stripXMLDecl(strings.TrimSpace(raw))
	if trimmed == "" {
		return nil, nil
	}
	var doc idListDoc
	var out []int64
	if err := stdxml.Unmarshal([]byte(trimmed), &doc); err == nil && len(doc.IDs) > 0 {
		for _, s := range doc.IDs {
			if id, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64); err == nil {
				out = append(out, id)
			}
		}
		return out, nil
	}
	for _, s := range splitSemiList(trimmed) {
		if id, err := strconv.ParseInt(s, 10, 64); err == nil {
			out = append(out, id)
		}
	}
	return out, nil
}
