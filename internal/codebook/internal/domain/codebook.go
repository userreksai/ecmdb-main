package domain

type Codebook struct {
	Id         int64
	Name       string
	Owner      string
	Code       string
	Language   string
	Secret     string
	Identifier string
	Version    int64 // 代码版本号，每次修改代码 +1
	// Description 用途说明
	Description string
	// Tags 分类标签，用于脚本库筛选
	Tags []string
	// Inputs 入参声明：脚本期望的工单字段 / 上游输出
	Inputs []Param
	// Outputs 出参声明：脚本通过结果通道输出的 JSON 字段，可在网关中按 <输出变量>.<字段> 引用
	Outputs []Param
}

// CodebookRevision 代码模板历史版本
type CodebookRevision struct {
	CodebookID int64
	Version    int64
	Code       string
	Language   string
	Ctime      int64
}
