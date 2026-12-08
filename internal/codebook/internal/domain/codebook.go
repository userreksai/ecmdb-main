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
}

// CodebookRevision 代码模板历史版本
type CodebookRevision struct {
	CodebookID int64
	Version    int64
	Code       string
	Language   string
	Ctime      int64
}
