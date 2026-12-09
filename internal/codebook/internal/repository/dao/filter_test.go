package dao

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

func TestListFilterToBson(t *testing.T) {
	testCases := []struct {
		name   string
		filter ListFilter
		want   bson.M
	}{
		{name: "无条件", filter: ListFilter{Keyword: "  "}, want: bson.M{}},
		{
			name:   "关键字转义正则元字符",
			filter: ListFilter{Keyword: " a.b* "},
			want: bson.M{"$or": bson.A{
				bson.M{"name": primitive.Regex{Pattern: `a\.b\*`, Options: "i"}},
				bson.M{"identifier": primitive.Regex{Pattern: `a\.b\*`, Options: "i"}},
			}},
		},
		{name: "标签精确匹配", filter: ListFilter{Tag: " 部署 "}, want: bson.M{"tags": "部署"}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, tc.filter.toBson())
		})
	}
}
