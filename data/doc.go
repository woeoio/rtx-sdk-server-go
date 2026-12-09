// Package data 包装 IRTXSAPIData / IRTXSAPIDataCollection（通用数据容器对象）。
//
// SDK 定义：Data（19 方法）+ DataCollection（6 方法），由根对象的
// CreateRTXSData / CreateRTXSDataCollection 工厂创建。
// 这两个对象是 SDK 传递结构化参数的通用容器，其他对象方法的参数/返回值常以它们承载。
// 已实现字符串/长整型/嵌套对象/集合的读写；BYTE 缓冲区因 SDK 使用 [in] BYTE* + 长度
// （非 retval）暂不提供 Go 层封装，可经 Data.Call 传参调用。
package data
