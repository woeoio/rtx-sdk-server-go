package xml

import (
	"testing"
	"time"
)

// 2026-12-13 真机：RTX 生成的 FileKey 含未转义的 < 和 "，标准 xml.Unmarshal 会报
// "unescaped < inside quoted string"，必须走容错解析，否则 OnFileUploaded 事件被丢弃。
func TestParseUploadFileInfoWeirdFileKeys(t *testing.T) {
	cases := []struct {
		name    string
		raw     string
		wantKey string
		wantSz  int64
	}{
		{
			name:    "key含裸尖括号竖线",
			raw:     `<?xml version="1.0" encoding="GB2312"?> <UploadFileInfo FileID="10FCC5CA-0280-452A-AAC6-4CD9D3D4ADCB" FileKey="><4a#t|,6zHN$hk" FileName="Envelope.dll" FileSize="214528" FileUploadTime="1797136587" FileSender="Xing" FileReceivers="hunter" />`,
			wantKey: `><4a#t|,6zHN$hk`,
			wantSz:  214528,
		},
		{
			name:    "key含裸双引号和尖括号",
			raw:     `<?xml version="1.0" encoding="GB2312"?> <UploadFileInfo FileID="3C69E6FE-3B8E-4A85-9F8D-7BF92FF0385A" FileKey="<vM"'mgHXxOAHK<" FileName="azip32.dll" FileSize="138240" FileUploadTime="1797136393" FileSender="Xing" FileReceivers="hunter" />`,
			wantKey: `<vM"'mgHXxOAHK<`,
			wantSz:  138240,
		},
		{
			name:    "普通key仍走标准解析",
			raw:     `<?xml version="1.0" encoding="GB2312"?> <UploadFileInfo FileID="F884FD6D" FileKey="TBZTz\$k=y?bL8n" FileName="normal.dll" FileSize="1682" FileUploadTime="1775285204" FileSender="Dong" FileReceivers="dzh;hunter;" />`,
			wantKey: `TBZTz\$k=y?bL8n`,
			wantSz:  1682,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f, err := ParseUploadFileInfo(tc.raw)
			if err != nil {
				t.Fatalf("ParseUploadFileInfo: %v", err)
			}
			if f.FileKey != tc.wantKey {
				t.Fatalf("FileKey = %q, want %q", f.FileKey, tc.wantKey)
			}
			if f.Size != tc.wantSz {
				t.Fatalf("Size = %d, want %d", f.Size, tc.wantSz)
			}
			if f.Name == "" || f.Sender == "" {
				t.Fatalf("Name/Sender 空: %+v", f)
			}
		})
	}
	// 正常 key 的 UploadTime 也应正确
	f, err := ParseUploadFileInfo(`<UploadFileInfo FileID="X" FileKey="k" FileName="n" FileSize="1" FileUploadTime="1775285204" FileSender="D" FileReceivers="h" />`)
	if err != nil || !f.UploadTime.Equal(time.Unix(1775285204, 0)) {
		t.Fatalf("UploadTime: %v %v", f, err)
	}
}
