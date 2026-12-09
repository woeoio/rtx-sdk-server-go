package xml

import "testing"

func TestParseOrganizationLists(t *testing.T) {
	users, err := ParseUserList(`<Users><User Name="aleck"/><User Name="dzh"/></Users>`)
	if err != nil || len(users) != 2 || users[0].Name != "aleck" {
		t.Fatalf("ParseUserList: %+v err=%v", users, err)
	}
	depts, err := ParseDeptList(`<Departments><Department Name="程序组"/></Departments>`)
	if err != nil || len(depts) != 1 || depts[0].Name != "程序组" {
		t.Fatalf("ParseDeptList: %+v err=%v", depts, err)
	}
	ids, err := ParseIDList(`<IDs><ID>10001</ID><ID>10002</ID></IDs>`)
	if err != nil || len(ids) != 2 || ids[1] != 10002 {
		t.Fatalf("ParseIDList(XML): %v err=%v", ids, err)
	}
	ids, err = ParseIDList("1;2;3;")
	if err != nil || len(ids) != 3 || ids[2] != 3 {
		t.Fatalf("ParseIDList(semicolon): %v err=%v", ids, err)
	}
}
