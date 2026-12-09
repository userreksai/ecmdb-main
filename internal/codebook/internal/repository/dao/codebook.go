package dao

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/userreksai/ecmdb-main/pkg/mongox"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

const (
	CodebookCollection = "c_codebook"
	// CodebookRevisionCollection 代码模板历史版本：每次创建/修改代码都保存一份，执行时可按版本取用
	CodebookRevisionCollection = "c_codebook_revision"
	// runnerCollection 执行单元集合（runner 模块），删除代码模板前检查引用
	runnerCollection = "c_runner"
)

// ErrDataNotFound 通用的数据没找到
var ErrDataNotFound = mongo.ErrNoDocuments

type CodebookDAO interface {
	CreateCodebook(ctx context.Context, c Codebook) (int64, error)
	DetailCodebook(ctx context.Context, id int64) (Codebook, error)
	ListCodebook(ctx context.Context, filter ListFilter, offset, limit int64) ([]Codebook, error)
	Count(ctx context.Context, filter ListFilter) (int64, error)
	UpdateCodebook(ctx context.Context, c Codebook) (int64, error)
	DeleteCodebook(ctx context.Context, id int64) (int64, error)
	FindBySecret(ctx context.Context, identifier string, secret string) (Codebook, error)
	FindByUid(ctx context.Context, identifier string) (Codebook, error)
	FindByUids(ctx context.Context, uids []string) ([]Codebook, error)
	// FindRevision 查询代码模板的指定历史版本
	FindRevision(ctx context.Context, codebookID, version int64) (CodebookRevision, error)
	// CountRunnerRefs 统计引用该代码模板的执行单元数量
	CountRunnerRefs(ctx context.Context, identifier string) (int64, error)
}

func NewCodebookDAO(db *mongox.Mongo) CodebookDAO {
	return &codebookDAO{
		db: db,
	}
}

type codebookDAO struct {
	db *mongox.Mongo
}

func (dao *codebookDAO) FindByUids(ctx context.Context, uids []string) ([]Codebook, error) {
	col := dao.db.Collection(CodebookCollection)
	filter := bson.M{"identifier": bson.M{"$in": uids}}

	cursor, err := col.Find(ctx, filter)
	var result []Codebook
	if err = cursor.All(ctx, &result); err != nil {
		return nil, fmt.Errorf("解码错误: %w", err)
	}
	if err = cursor.Err(); err != nil {
		return nil, fmt.Errorf("游标遍历错误: %w", err)
	}
	return result, nil
}

func (dao *codebookDAO) FindByUid(ctx context.Context, identifier string) (Codebook, error) {
	col := dao.db.Collection(CodebookCollection)
	filter := bson.M{}
	filter["identifier"] = identifier

	var result Codebook
	if err := col.FindOne(ctx, filter).Decode(&result); err != nil {
		return Codebook{}, fmt.Errorf("解码错误: %w", err)
	}
	return result, nil
}

func (dao *codebookDAO) CreateCodebook(ctx context.Context, c Codebook) (int64, error) {
	c.Id = dao.db.GetIdGenerator(CodebookCollection)
	col := dao.db.Collection(CodebookCollection)
	now := time.Now()
	c.Ctime, c.Utime = now.UnixMilli(), now.UnixMilli()
	c.Version = 1

	_, err := col.InsertOne(ctx, c)
	if err != nil {
		return 0, fmt.Errorf("插入数据错误: %w", err)
	}
	if err = dao.saveRevision(ctx, c); err != nil {
		return 0, err
	}

	return c.Id, nil
}

func (dao *codebookDAO) DetailCodebook(ctx context.Context, id int64) (Codebook, error) {
	col := dao.db.Collection(CodebookCollection)
	filter := bson.M{"id": id}

	var t Codebook
	if err := col.FindOne(ctx, filter).Decode(&t); err != nil {
		return Codebook{}, fmt.Errorf("解码错误，%w", err)
	}

	return t, nil
}

func (dao *codebookDAO) ListCodebook(ctx context.Context, f ListFilter, offset, limit int64) ([]Codebook, error) {
	col := dao.db.Collection(CodebookCollection)
	filter := f.toBson()
	opts := &options.FindOptions{
		Sort:  bson.D{{Key: "ctime", Value: -1}},
		Limit: &limit,
		Skip:  &offset,
	}

	cursor, err := col.Find(ctx, filter, opts)
	defer cursor.Close(ctx)
	if err != nil {
		return nil, fmt.Errorf("查询错误, %w", err)
	}

	var result []Codebook
	if err = cursor.All(ctx, &result); err != nil {
		return nil, fmt.Errorf("解码错误: %w", err)
	}
	if err = cursor.Err(); err != nil {
		return nil, fmt.Errorf("游标遍历错误: %w", err)
	}
	return result, nil
}

func (dao *codebookDAO) Count(ctx context.Context, f ListFilter) (int64, error) {
	col := dao.db.Collection(CodebookCollection)
	filer := f.toBson()

	count, err := col.CountDocuments(ctx, filer)
	if err != nil {
		return 0, fmt.Errorf("文档计数错误: %w", err)
	}

	return count, nil
}

// UpdateCodebook 修改代码模板。代码或语言变化时版本号 +1 并保存历史版本（乐观锁防止并发覆盖），
// 正在执行或重试中的流程仍按固定的旧版本执行。
func (dao *codebookDAO) UpdateCodebook(ctx context.Context, c Codebook) (int64, error) {
	col := dao.db.Collection(CodebookCollection)
	current, err := dao.DetailCodebook(ctx, c.Id)
	if err != nil {
		return 0, err
	}
	now := time.Now().UnixMilli()
	set := bson.M{
		"name":        c.Name,
		"code":        c.Code,
		"owner":       c.Owner,
		"utime":       now,
		"description": c.Description,
		"tags":        c.Tags,
		"inputs":      c.Inputs,
		"outputs":     c.Outputs,
	}
	if c.Language != "" {
		set["language"] = c.Language
	} else {
		c.Language = current.Language
	}

	codeChanged := current.Code != c.Code || current.Language != c.Language
	if codeChanged {
		if current.Version == 0 {
			// 历史数据没有版本：先把修改前的内容存为版本 1
			current.Version = 1
			if err = dao.saveRevision(ctx, current); err != nil {
				return 0, err
			}
		}
		set["version"] = current.Version + 1
	}

	filter := bson.M{"id": c.Id, "utime": current.Utime}
	result, err := col.UpdateOne(ctx, filter, bson.M{"$set": set})
	if err != nil {
		return 0, fmt.Errorf("修改文档操作: %w", err)
	}
	if result.MatchedCount == 0 {
		return 0, ErrConcurrentUpdate
	}
	if codeChanged {
		c.Identifier, c.Version, c.Ctime = current.Identifier, current.Version+1, now
		if err = dao.saveRevision(ctx, c); err != nil {
			return 0, err
		}
	}
	return result.ModifiedCount, nil
}

func (dao *codebookDAO) saveRevision(ctx context.Context, c Codebook) error {
	_, err := dao.db.Collection(CodebookRevisionCollection).UpdateOne(ctx,
		bson.M{"codebook_id": c.Id, "version": c.Version},
		bson.M{"$setOnInsert": CodebookRevision{
			CodebookID: c.Id, Version: c.Version, Code: c.Code, Language: c.Language, Ctime: time.Now().UnixMilli(),
		}},
		options.Update().SetUpsert(true))
	if err != nil {
		return fmt.Errorf("保存代码模板历史版本失败: %w", err)
	}
	return nil
}

func (dao *codebookDAO) FindRevision(ctx context.Context, codebookID, version int64) (CodebookRevision, error) {
	var r CodebookRevision
	err := dao.db.Collection(CodebookRevisionCollection).
		FindOne(ctx, bson.M{"codebook_id": codebookID, "version": version}).Decode(&r)
	if err != nil {
		return CodebookRevision{}, fmt.Errorf("查询代码模板 %d 版本 %d 失败: %w", codebookID, version, err)
	}
	return r, nil
}

func (dao *codebookDAO) CountRunnerRefs(ctx context.Context, identifier string) (int64, error) {
	if identifier == "" {
		return 0, nil
	}
	count, err := dao.db.Collection(runnerCollection).CountDocuments(ctx, bson.M{"codebook_uid": identifier})
	if err != nil {
		return 0, fmt.Errorf("统计执行单元引用失败: %w", err)
	}
	return count, nil
}

func (dao *codebookDAO) DeleteCodebook(ctx context.Context, id int64) (int64, error) {
	col := dao.db.Collection(CodebookCollection)
	filter := bson.M{"id": id}

	result, err := col.DeleteOne(ctx, filter)
	if err != nil {
		return 0, fmt.Errorf("删除文档错误: %w", err)
	}

	return result.DeletedCount, nil
}

func (dao *codebookDAO) FindBySecret(ctx context.Context, identifier string, secret string) (Codebook, error) {
	col := dao.db.Collection(CodebookCollection)
	filter := bson.M{}
	filter["identifier"] = identifier
	filter["secret"] = secret

	var result Codebook
	if err := col.FindOne(ctx, filter).Decode(&result); err != nil {
		return Codebook{}, fmt.Errorf("解码错误: %w", err)
	}
	return result, nil
}

type Codebook struct {
	Id          int64    `bson:"id"`
	Name        string   `bson:"name"`
	Owner       string   `bson:"owner"`
	Identifier  string   `bson:"identifier"` // 唯一标识
	Code        string   `bson:"code"`
	Language    string   `bson:"language"`
	Secret      string   `bson:"secret"`  // 密钥信息
	Version     int64    `bson:"version"` // 代码版本号，每次修改代码 +1；历史数据为 0
	Description string   `bson:"description"`
	Tags        []string `bson:"tags"`
	Inputs      []Param  `bson:"inputs"`
	Outputs     []Param  `bson:"outputs"`
	Ctime       int64    `bson:"ctime"`
	Utime       int64    `bson:"utime"`
}

// Param 脚本入参 / 出参声明
type Param struct {
	Name        string `bson:"name"`
	Label       string `bson:"label"`
	Type        string `bson:"type"`
	Required    bool   `bson:"required"`
	Default     string `bson:"default"`
	Description string `bson:"description"`
}

// ListFilter 脚本列表筛选条件
type ListFilter struct {
	Keyword string
	Tag     string
}

// toBson 关键字按名称 / 唯一标识做不区分大小写的模糊匹配（转义正则元字符，防止注入与回溯），标签精确匹配
func (f ListFilter) toBson() bson.M {
	filter := bson.M{}
	if kw := strings.TrimSpace(f.Keyword); kw != "" {
		pattern := primitive.Regex{Pattern: regexp.QuoteMeta(kw), Options: "i"}
		filter["$or"] = bson.A{bson.M{"name": pattern}, bson.M{"identifier": pattern}}
	}
	if tag := strings.TrimSpace(f.Tag); tag != "" {
		filter["tags"] = tag
	}
	return filter
}

// ErrConcurrentUpdate 修改期间代码模板已被他人修改
var ErrConcurrentUpdate = errors.New("代码模板已被他人修改，请刷新后重试")

// CodebookRevision 代码模板历史版本
type CodebookRevision struct {
	CodebookID int64  `bson:"codebook_id"`
	Version    int64  `bson:"version"`
	Code       string `bson:"code"`
	Language   string `bson:"language"`
	Ctime      int64  `bson:"ctime"`
}
