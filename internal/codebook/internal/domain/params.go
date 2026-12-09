package domain

import (
	"fmt"
	"regexp"
	"strings"
)

// ParamType 脚本参数类型（与 GitHub Actions inputs / Rundeck options 类似，只做声明与校验提示）
type ParamType string

const (
	ParamString  ParamType = "string"
	ParamNumber  ParamType = "number"
	ParamBoolean ParamType = "boolean"
	ParamJSON    ParamType = "json"
)

const (
	// MaxParams 单个脚本最多声明的入参 / 出参数量
	MaxParams = 50
	// MaxTags 单个脚本最多的分类标签数量
	MaxTags = 10
	// MaxTagLength 单个标签最大长度（字符）
	MaxTagLength = 20
	// MaxDescriptionLength 描述最大长度（字符）
	MaxDescriptionLength = 500
)

// paramNamePattern 参数名需能作为脚本入参键与网关表达式标识符使用
var paramNamePattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// Param 脚本入参 / 出参声明
type Param struct {
	Name        string    // 参数名（入参对应工单字段或上游输出键，出参对应脚本输出 JSON 的字段）
	Label       string    // 显示名
	Type        ParamType // 类型，默认 string
	Required    bool      // 入参是否必填（出参忽略）
	Default     string    // 入参默认值（出参忽略），试运行时用于预填
	Description string    // 说明
}

// Normalize 去除首尾空白并补默认类型
func (p Param) Normalize() Param {
	p.Name = strings.TrimSpace(p.Name)
	p.Label = strings.TrimSpace(p.Label)
	p.Description = strings.TrimSpace(p.Description)
	p.Type = ParamType(strings.ToLower(strings.TrimSpace(string(p.Type))))
	if p.Type == "" {
		p.Type = ParamString
	}
	return p
}

// NormalizeParams 规范化并校验参数声明：名称合法、不重复、类型受支持、数量有上限
func NormalizeParams(kind string, params []Param) ([]Param, error) {
	if len(params) > MaxParams {
		return nil, fmt.Errorf("%s不能超过 %d 个", kind, MaxParams)
	}
	result := make([]Param, 0, len(params))
	seen := make(map[string]struct{}, len(params))
	for _, raw := range params {
		p := raw.Normalize()
		if !paramNamePattern.MatchString(p.Name) {
			return nil, fmt.Errorf("%s名 %q 只能包含字母、数字、下划线且不能以数字开头", kind, p.Name)
		}
		if _, dup := seen[p.Name]; dup {
			return nil, fmt.Errorf("%s %s 重复", kind, p.Name)
		}
		seen[p.Name] = struct{}{}
		switch p.Type {
		case ParamString, ParamNumber, ParamBoolean, ParamJSON:
		default:
			return nil, fmt.Errorf("%s %s 的类型 %q 不受支持", kind, p.Name, p.Type)
		}
		result = append(result, p)
	}
	return result, nil
}

// NormalizeTags 去空白、去重并校验标签数量与长度
func NormalizeTags(tags []string) ([]string, error) {
	result := make([]string, 0, len(tags))
	seen := make(map[string]struct{}, len(tags))
	for _, raw := range tags {
		tag := strings.TrimSpace(raw)
		if tag == "" {
			continue
		}
		if len([]rune(tag)) > MaxTagLength {
			return nil, fmt.Errorf("标签 %q 不能超过 %d 个字符", tag, MaxTagLength)
		}
		if _, dup := seen[tag]; dup {
			continue
		}
		seen[tag] = struct{}{}
		result = append(result, tag)
	}
	if len(result) > MaxTags {
		return nil, fmt.Errorf("标签不能超过 %d 个", MaxTags)
	}
	return result, nil
}

// Normalize 校验并规范化脚本的描述、标签与参数声明
func (c Codebook) Normalize() (Codebook, error) {
	c.Description = strings.TrimSpace(c.Description)
	if len([]rune(c.Description)) > MaxDescriptionLength {
		return c, fmt.Errorf("描述不能超过 %d 个字符", MaxDescriptionLength)
	}
	var err error
	if c.Tags, err = NormalizeTags(c.Tags); err != nil {
		return c, err
	}
	if c.Inputs, err = NormalizeParams("入参", c.Inputs); err != nil {
		return c, err
	}
	if c.Outputs, err = NormalizeParams("出参", c.Outputs); err != nil {
		return c, err
	}
	return c, nil
}

// ListFilter 脚本列表筛选条件
type ListFilter struct {
	Keyword string // 名称 / 唯一标识模糊匹配
	Tag     string // 标签精确匹配
}
