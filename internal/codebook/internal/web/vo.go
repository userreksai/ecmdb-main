package web

type CreateCodebookReq struct {
	Name       string `json:"name"`
	Owner      string `json:"owner"`
	Code       string `json:"code"`
	Language   string `json:"language"`
	Identifier string `json:"identifier"`
	CodebookMeta
}

// CodebookMeta 脚本的描述、分类标签与入参 / 出参声明
type CodebookMeta struct {
	Description string   `json:"description"`
	Tags        []string `json:"tags"`
	Inputs      []Param  `json:"inputs"`
	Outputs     []Param  `json:"outputs"`
}

// Param 脚本入参 / 出参声明
type Param struct {
	Name        string `json:"name"`
	Label       string `json:"label"`
	Type        string `json:"type"`
	Required    bool   `json:"required"`
	Default     string `json:"default"`
	Description string `json:"description"`
}

type DetailCodebookReq struct {
	Id int64 `json:"id"`
}

type UpdateCodebookReq struct {
	Id       int64  `json:"id"`
	Name     string `json:"name"`
	Owner    string `json:"owner"`
	Code     string `json:"code"`
	Language string `json:"language"`
	CodebookMeta
}

type DeleteCodebookReq struct {
	Id int64 `json:"id"`
}

type Page struct {
	Offset int64 `json:"offset,omitempty"`
	Limit  int64 `json:"limit,omitempty"`
}

type ListCodebookReq struct {
	Page
	// Keyword 按名称 / 唯一标识模糊搜索
	Keyword string `json:"keyword,omitempty"`
	// Tag 按标签筛选
	Tag string `json:"tag,omitempty"`
}

type Codebook struct {
	Id         int64  `json:"id"`
	Name       string `json:"name"`
	Owner      string `json:"owner"`
	Identifier string `json:"identifier"`
	Code       string `json:"code"`
	Language   string `json:"language"`
	Secret     string `json:"secret"`
	Version    int64  `json:"version"`
	CodebookMeta
}

type RetrieveCodebooks struct {
	Total     int64      `json:"total"`
	Codebooks []Codebook `json:"codebooks"`
}
