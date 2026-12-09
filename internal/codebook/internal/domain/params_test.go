package domain

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCodebookNormalize(t *testing.T) {
	testCases := []struct {
		name    string
		input   Codebook
		want    Codebook
		wantErr string
	}{
		{
			name: "规范化描述、标签与参数",
			input: Codebook{
				Description: "  部署脚本 ",
				Tags:        []string{" 部署 ", "部署", "", "k8s"},
				Inputs:      []Param{{Name: " env ", Required: true}, {Name: "replicas", Type: "Number"}},
				Outputs:     []Param{{Name: "version"}},
			},
			want: Codebook{
				Description: "部署脚本",
				Tags:        []string{"部署", "k8s"},
				Inputs:      []Param{{Name: "env", Type: ParamString, Required: true}, {Name: "replicas", Type: ParamNumber}},
				Outputs:     []Param{{Name: "version", Type: ParamString}},
			},
		},
		{name: "参数名非法", input: Codebook{Inputs: []Param{{Name: "1env"}}}, wantErr: "入参名"},
		{name: "参数重复", input: Codebook{Outputs: []Param{{Name: "a"}, {Name: " a"}}}, wantErr: "出参 a 重复"},
		{name: "类型不支持", input: Codebook{Inputs: []Param{{Name: "a", Type: "file"}}}, wantErr: "不受支持"},
		{name: "标签过长", input: Codebook{Tags: []string{strings.Repeat("长", MaxTagLength+1)}}, wantErr: "标签"},
		{name: "描述过长", input: Codebook{Description: strings.Repeat("x", MaxDescriptionLength+1)}, wantErr: "描述"},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := tc.input.Normalize()
			if tc.wantErr != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tc.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestNormalizeTagsLimit(t *testing.T) {
	tags := make([]string, MaxTags+1)
	for i := range tags {
		tags[i] = string(rune('a' + i))
	}
	_, err := NormalizeTags(tags)
	assert.Error(t, err)
}
