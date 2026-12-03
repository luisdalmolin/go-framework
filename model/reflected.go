package model

import (
	"context"
	"fmt"
	"reflect"
	"slices"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/internal/hooks"
)

// KeyField returns the ID struct field of model type t for reflection-based
// callers such as the queue serializer. Its Index is the field's path from t,
// so it reaches an ID in an embedded struct. It returns an error if t is not
// a struct with an ID field or if t is a join-row wrapper struct.
func KeyField(t reflect.Type) (reflect.StructField, error) {
	if t.Kind() != reflect.Struct {
		return reflect.StructField{}, fmt.Errorf("model: a model is a struct with an ID field, but %s is a %s", t, t.Kind())
	}
	if holdsJoinRow(t) {
		return reflect.StructField{}, fmt.Errorf("model: %s holds a join row, so it isn't a model of its own", t)
	}
	if _, ok := t.FieldByName("ID"); !ok {
		return reflect.StructField{}, fmt.Errorf("model: a model's key is its ID field, but %s has no ID field", t)
	}

	path := slices.Clone(schemaFor(t).key.Index)
	field := t.FieldByIndex(path)
	field.Index = path

	return field, nil
}

// FindAll loads all rows of model type t whose primary keys are in keys from
// ctx's database connection without eager-loading relationships, returning a
// reflect.Value holding []t in database order and skipping missing keys.
func FindAll(ctx context.Context, t reflect.Type, keys []any) (reflect.Value, error) {
	s := schemaFor(t)
	models := reflect.New(reflect.SliceOf(t))
	err := db.Table(s.table).Select(s.table+".*").WhereIn(s.table+"."+s.key.Column, keys).GetInto(ctx, models.Interface())

	return models.Elem(), err
}

func init() {
	hooks.ModelScope = func(t reflect.Type, name string) (func(q *db.Query) *db.Query, error) {
		scope, ok := scopeOf(t, schemaFor(t), name)
		if !ok {
			return nil, fmt.Errorf("model: %s has no method func (%[1]s) %[2]s(q *model.Builder[%[1]s]) *model.Builder[%[1]s]", t.Name(), name)
		}

		return scope, nil
	}
	hooks.ModelRows = func(ctx context.Context, t reflect.Type, name, column string, keys []any) (reflect.Value, error) {
		s := schemaFor(t)
		method := reflect.New(t).MethodByName(name)
		b := reflect.New(method.Type().In(0).Elem()).Interface().(scopeBuilder)
		b.start(db.Table(s.table).Select(s.table + ".*"))

		return method.Call([]reflect.Value{reflect.ValueOf(b)})[0].Interface().(scopeBuilder).rows(ctx, column, keys)
	}
}

// WithoutRelations returns a copy of model m with all relationship fields and
// aggregate fields (counts, sums, averages, mins, maxes, and exists flags)
// reset to their zero values.
func WithoutRelations(m reflect.Value) reflect.Value {
	copied := reflect.New(m.Type()).Elem()
	copied.Set(m)
	for _, r := range schemaFor(m.Type()).relations {
		copied.FieldByIndex(r.index).SetZero()
		for _, a := range r.aggregates {
			copied.FieldByIndex(a.index).SetZero()
		}
	}

	return copied
}

// TableOf returns the table of model type t, for reflection-based callers:
// the plural snake_case form of its type name, or what its TableName method
// returns. It returns an error if t isn't a model.
func TableOf(t reflect.Type) (string, error) {
	if _, err := KeyField(t); err != nil {
		return "", err
	}

	return schemaFor(t).table, nil
}

// MorphNameOf returns the morph name of type t, as [MorphName] does for a
// type known only by reflection: what its MorphName method returns, or its
// type name in snake case. Like MorphName, it doesn't check that t is a
// model.
func MorphNameOf(t reflect.Type) string {
	return morphNameOf(t)
}

// RelationshipKind is the kind of a relationship, as its model tag names
// it, such as has_many.
type RelationshipKind string

// The kinds of relationship.
const (
	BelongsTo      RelationshipKind = "belongs_to"
	HasOne         RelationshipKind = "has_one"
	HasMany        RelationshipKind = "has_many"
	BelongsToMany  RelationshipKind = "belongs_to_many"
	HasOneThrough  RelationshipKind = "has_one_through"
	HasManyThrough RelationshipKind = "has_many_through"
	MorphTo        RelationshipKind = "morph_to"
	MorphOne       RelationshipKind = "morph_one"
	MorphMany      RelationshipKind = "morph_many"
	MorphToMany    RelationshipKind = "morph_to_many"
	MorphedByMany  RelationshipKind = "morphed_by_many"
)

// A Relationship describes a relationship field of a model, as
// [Relationships] returns it. A key, table, or column that the field's tag
// leaves out holds the default that Laravel uses for it. Columns are
// unqualified, so a caller that joins the tables under aliases can qualify
// them itself; each field says which table its column is on.
type Relationship struct {
	// Name is the relationship's name, the field's name in snake case, as
	// With, Has, and Related take it, such as published_posts.
	Name string
	// Field is the relationship's struct field. Its Index is the field's
	// path from the model, as [reflect.Value.FieldByIndex] takes it.
	Field reflect.StructField
	// Kind is the relationship's kind.
	Kind RelationshipKind
	// Related is the related model. For a belongs_to_many field whose
	// elements embed the model and hold a join row, it's the model they
	// embed. For morph_to, it's the interface that the related models
	// implement.
	Related reflect.Type

	// LocalKey is the column of the model's table whose value finds the
	// related rows, such as id for has_many or user_id for belongs_to. For
	// morph_to, it's the key column, such as commentable_id. A through
	// relationship has none; see Through.
	LocalKey string
	// RemoteKey is the column that holds LocalKey's value: on the related
	// table, such as user_id for has_many or id for belongs_to, or on the
	// join table for belongs_to_many, morph_to_many, and morphed_by_many,
	// such as post_id. A through relationship has none, and neither does
	// morph_to, since each of its models has its own key.
	RemoteKey string

	// JoinTable is the join table of a belongs_to_many, morph_to_many, or
	// morphed_by_many relationship, or nil.
	JoinTable *JoinTable
	// Morph is the type column of a polymorphic relationship and the morph
	// name it holds for the relationship's rows, or nil.
	Morph *Morph
	// Through names a through relationship's relationships: the model's
	// relationship to the intermediate model, then the intermediate model's
	// relationship to the related model, such as environments and
	// deployments. Describe each with Relationships to follow it, as
	// Laravel does, including the scope and morph type of each.
	Through []string
	// Scope is the name of the method that keeps the related rows the
	// relationship holds, from its scope option, or "". It's a method of
	// the field's element type: Related, or for a belongs_to_many field
	// whose elements hold a join row, the element type that embeds it.
	Scope string
	// OfMany is how a has_one, morph_one, or has_one_through relationship
	// picks one of many related rows, from its of_many option, or nil.
	OfMany *OfMany
}

// A JoinTable is the table that links the models of a many-to-many
// relationship, and its columns.
type JoinTable struct {
	// Table is the join table, such as post_tag.
	Table string
	// ParentColumn is the join table's column that holds the model's key,
	// such as post_id.
	ParentColumn string
	// RelatedColumn is the join table's column that holds the related
	// model's key, such as tag_id.
	RelatedColumn string
	// RelatedKey is the related table's column that RelatedColumn holds:
	// the related model's key, such as id.
	RelatedKey string
}

// A Morph is the type column of a polymorphic relationship, and the morph
// name that it holds for the relationship's rows.
type Morph struct {
	// Column is the type column, such as commentable_type: on the related
	// table for morph_one and morph_many, on the join table for
	// morph_to_many and morphed_by_many, and on the model's own table for
	// morph_to.
	Column string
	// Name is the morph name the column holds for the relationship's rows,
	// such as post, or "" for morph_to, whose rows hold the names of
	// several models.
	Name string
}

// OfMany is how a relationship picks one of many related rows: the one
// with the largest value of Column, or with Desc false, the smallest, with
// ties broken by the key in the same direction. An empty Column picks by
// the key, as of_many=latest and of_many=oldest do.
type OfMany struct {
	Column string
	Desc   bool
}

// Relationships describes the relationships that model type t declares, in
// the order of its fields, for reflection-based callers such as admin
// panels, API generators, and query packages that walk a model's
// relationships:
//
//	relationships, err := model.Relationships(reflect.TypeFor[Post]())
//	for _, r := range relationships {
//		fmt.Println(r.Name, r.Kind, r.Related, r.LocalKey, r.RemoteKey)
//	}
//
// It returns an error if t isn't a model. It panics, as using the
// relationship would, if a through relationship names a relationship the
// models don't have, or a polymorphic one names a morph_to relationship or
// columns they don't have; it doesn't check scope methods, which run when a
// query uses them.
func Relationships(t reflect.Type) ([]Relationship, error) {
	if _, err := KeyField(t); err != nil {
		return nil, err
	}
	s := schemaFor(t)
	relationships := make([]Relationship, len(s.relations))
	for i, r := range s.relations {
		relationships[i] = r.describe(t, s)
	}

	return relationships, nil
}

// describe returns r, a relationship of s, the schema of t, as
// [Relationships] reports it.
func (r *relation) describe(t reflect.Type, s *schema) Relationship {
	field := t.FieldByIndex(r.index)
	field.Index = slices.Clone(r.index)
	d := Relationship{Name: r.name, Field: field, Kind: RelationshipKind(r.kind), Related: r.related, Scope: r.scope, Through: slices.Clone(r.through)}
	if r.ofMany != nil {
		d.OfMany = &OfMany{Column: r.ofMany.column, Desc: r.ofMany.desc}
	}

	switch {
	case r.kind == morphTo:
		typ, key := s.morphColumns(r)
		d.LocalKey = key.Column
		d.Morph = &Morph{Column: typ.Column}
		return d
	case r.kind.isThrough():
		// Check both relationships, as using this one would.
		r.hops(s, schemaFor(r.related))
		d.Related = schemaFor(r.related).model
		return d
	}

	related := schemaFor(r.related)
	d.Related = related.model
	k := r.keys(s, related)
	d.LocalKey = k.local
	remoteTable := related.table
	switch {
	case r.kind.joined():
		remoteTable = r.joinTable(s, related)
		d.JoinTable = &JoinTable{Table: remoteTable, ParentColumn: r.parentColumnFor(s), RelatedColumn: r.relatedColumnFor(related), RelatedKey: related.key.Column}
		if column, name := r.joinMorph(s, related); column != "" {
			d.Morph = &Morph{Column: column, Name: name}
		}
	case r.kind == morphOne || r.kind == morphMany:
		column, name := r.morphType(s)
		d.Morph = &Morph{Column: column, Name: name}
	}
	d.RemoteKey = strings.TrimPrefix(k.remote, remoteTable+".")

	return d
}
