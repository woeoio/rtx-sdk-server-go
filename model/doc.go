// Package model 定义 RTX SDK 的纯数据模型，无任何 COM / go-ole 依赖。
//
// 本包可被根包、对象域包、xml 包和上层消费者任意 import，不产生循环依赖。
// 约定：这里的类型是"值对象"，字段对应 SDK 数据格式（RTXCData / UploadFileInfo / 组织 XML）
// 解析后的结果，不含 COM 对象引用、不做 SDK 调用。
package model
