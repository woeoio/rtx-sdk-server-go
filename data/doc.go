// Package data 包装 IRTXSAPIData / IRTXSAPIDataCollection（通用数据容器对象）。
//
// SDK 定义：Data（19 方法）+ DataCollection（6 方法），由根对象的
// CreateRTXSData / CreateRTXSDataCollection 工厂创建。
// 这两个对象是 SDK 传递结构化参数的通用容器，其他对象方法的参数/返回值常以它们承载。
// TODO(实现期): 对照官方清单补齐读写方法，作为其他对象域的底层数据桥接。
package data
