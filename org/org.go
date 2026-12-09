//go:build windows

package org

import (
	"github.com/woeoio/rtx-sdk-server-go/core"
	"github.com/woeoio/rtx-sdk-server-go/model"
)

// Org 聚合组织域四个管理器（骨架）。
// TODO(实现期): 按官方方法清单拆分/补齐，例如：
//   Dept:  GetDeptList / GetDeptInfo / AddDept / ...
//   User:  GetUserList / GetUserInfo / AddUser / ...
//   Org:   SyncOrgStruct / ...
//   Group: GetDisGroupList / CreateDisGroup / ...
type Org interface {
	GetDeptList() ([]model.Dept, error)
	GetUserList(deptID int64) ([]model.User, error)
	GetDisGroups() ([]model.DisGroup, error)

	Session() core.Session
}

func New(s core.Session) (Org, error) {
	panic("org.New: TODO — 实现期填充")
}
