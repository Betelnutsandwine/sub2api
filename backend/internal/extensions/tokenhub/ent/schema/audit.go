package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/dialect"
	"entgo.io/ent/dialect/entsql"
	entschema "entgo.io/ent/schema"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

type OrganizationBalanceTransaction struct{ ent.Schema }

func (OrganizationBalanceTransaction) Annotations() []entschema.Annotation {
	return []entschema.Annotation{emptyFieldsAnnotation(), entsql.Annotation{Table: "organization_balance_transactions"}}
}
func (OrganizationBalanceTransaction) Fields() []ent.Field {
	return []ent.Field{field.Int64("organization_id"), field.Int64("actor_user_id").Optional().Nillable(), field.String("type").MaxLen(30), field.String("reference_type").MaxLen(30).Default(""), field.String("reference_id").MaxLen(100).Default(""), field.Float("amount").SchemaType(map[string]string{dialect.Postgres: "decimal(20,10)"}), field.Float("balance_after").SchemaType(map[string]string{dialect.Postgres: "decimal(20,10)"}), field.String("notes").SchemaType(map[string]string{dialect.Postgres: "text"}).Default(""), field.Time("created_at").Default(time.Now).Immutable()}
}
func (OrganizationBalanceTransaction) Indexes() []ent.Index {
	return []ent.Index{index.Fields("organization_id", "created_at"), index.Fields("reference_type", "reference_id")}
}
func (OrganizationBalanceTransaction) Edges() []ent.Edge {
	return []ent.Edge{edge.From("organization", Organization.Type).Ref("balance_transactions").Field("organization_id").Unique().Required()}
}

type OrganizationAuditLog struct{ ent.Schema }

func (OrganizationAuditLog) Annotations() []entschema.Annotation {
	return []entschema.Annotation{emptyFieldsAnnotation(), entsql.Annotation{Table: "organization_audit_logs"}}
}
func (OrganizationAuditLog) Fields() []ent.Field {
	return []ent.Field{field.Int64("organization_id"), field.Int64("actor_user_id").Optional().Nillable(), field.String("actor_type").MaxLen(32).Default("user"), field.String("category").MaxLen(32), field.String("action").MaxLen(64), field.String("target_type").MaxLen(64).Default(""), field.String("target_id").MaxLen(128).Default(""), field.JSON("changes", map[string]interface{}{}).SchemaType(map[string]string{dialect.Postgres: "jsonb"}), field.String("summary").SchemaType(map[string]string{dialect.Postgres: "text"}).Default(""), field.Time("created_at").Default(time.Now).Immutable()}
}
func (OrganizationAuditLog) Indexes() []ent.Index {
	return []ent.Index{index.Fields("organization_id", "created_at"), index.Fields("organization_id", "category"), index.Fields("organization_id", "actor_user_id", "created_at")}
}
func (OrganizationAuditLog) Edges() []ent.Edge {
	return []ent.Edge{edge.From("organization", Organization.Type).Ref("audit_logs").Field("organization_id").Unique().Required()}
}

type UserLoginRecord struct{ ent.Schema }

func (UserLoginRecord) Annotations() []entschema.Annotation {
	return []entschema.Annotation{emptyFieldsAnnotation(), entsql.Annotation{Table: "user_login_records"}}
}
func (UserLoginRecord) Fields() []ent.Field {
	return []ent.Field{field.Int64("user_id"), field.Time("login_at").Default(time.Now), field.String("device").MaxLen(120).Default(""), field.String("region").MaxLen(120).Default(""), field.String("ip_address").MaxLen(64).Default(""), field.String("user_agent").SchemaType(map[string]string{dialect.Postgres: "text"}).Default(""), field.String("status").MaxLen(32).Default("success"), field.Time("created_at").Default(time.Now).Immutable(), field.Time("updated_at").Default(time.Now).UpdateDefault(time.Now)}
}
func (UserLoginRecord) Indexes() []ent.Index { return []ent.Index{index.Fields("user_id", "login_at")} }
