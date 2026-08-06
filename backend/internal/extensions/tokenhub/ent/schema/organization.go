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

// fieldsAnnotation keeps Ent v0.14 generation compatible with Go 1.26's
// stricter template nil-chain handling. It does not override any struct tags.
type fieldsAnnotation struct {
	StructTag map[string]string
}

func (fieldsAnnotation) Name() string { return "Fields" }

func emptyFieldsAnnotation() fieldsAnnotation {
	return fieldsAnnotation{StructTag: map[string]string{}}
}

type Organization struct{ ent.Schema }

func (Organization) Annotations() []entschema.Annotation {
	return []entschema.Annotation{emptyFieldsAnnotation(), entsql.Annotation{Table: "organizations"}}
}
func (Organization) Fields() []ent.Field {
	return []ent.Field{
		field.String("name").MaxLen(120).NotEmpty(),
		field.String("status").MaxLen(20).Default("active"),
		field.Float("balance").SchemaType(map[string]string{dialect.Postgres: "decimal(20,8)"}).Default(0),
		field.Float("frozen_balance").SchemaType(map[string]string{dialect.Postgres: "decimal(20,8)"}).Default(0),
		field.Float("default_monthly_budget_usd").SchemaType(map[string]string{dialect.Postgres: "decimal(20,8)"}).Default(0),
		field.Int("default_rpm_limit").Default(0), field.Int("max_members").Default(20).Positive(),
		field.Int64("created_by"),
		field.Time("created_at").Default(time.Now).Immutable().SchemaType(map[string]string{dialect.Postgres: "timestamptz"}),
		field.Time("updated_at").Default(time.Now).UpdateDefault(time.Now).SchemaType(map[string]string{dialect.Postgres: "timestamptz"}),
		field.Time("deleted_at").Optional().Nillable().SchemaType(map[string]string{dialect.Postgres: "timestamptz"}),
	}
}
func (Organization) Indexes() []ent.Index {
	return []ent.Index{index.Fields("status"), index.Fields("created_by"), index.Fields("deleted_at")}
}
func (Organization) Edges() []ent.Edge {
	return []ent.Edge{
		edge.To("members", OrganizationMember.Type),
		edge.To("invitations", OrganizationInvitation.Type),
		edge.To("allowed_groups", OrganizationAllowedGroup.Type),
		edge.To("subscriptions", OrganizationSubscription.Type),
		edge.To("member_monthly_usage", OrganizationMemberMonthlyUsage.Type),
		edge.To("platform_quotas", OrganizationPlatformQuota.Type),
		edge.To("balance_transactions", OrganizationBalanceTransaction.Type),
		edge.To("audit_logs", OrganizationAuditLog.Type),
	}
}

type OrganizationMember struct{ ent.Schema }

func (OrganizationMember) Annotations() []entschema.Annotation {
	return []entschema.Annotation{emptyFieldsAnnotation(), entsql.Annotation{Table: "organization_members"}}
}
func (OrganizationMember) Fields() []ent.Field {
	return []ent.Field{
		field.Int64("organization_id"), field.Int64("user_id"),
		field.String("role").MaxLen(20).Default("member"), field.String("status").MaxLen(20).Default("active"),
		field.Float("monthly_budget_usd").SchemaType(map[string]string{dialect.Postgres: "decimal(20,8)"}).Optional().Nillable(),
		field.Int("rpm_limit").Optional().Nillable(),
		field.Time("joined_at").Default(time.Now).SchemaType(map[string]string{dialect.Postgres: "timestamptz"}),
		field.Time("removed_at").Optional().Nillable().SchemaType(map[string]string{dialect.Postgres: "timestamptz"}),
		field.Time("created_at").Default(time.Now).Immutable().SchemaType(map[string]string{dialect.Postgres: "timestamptz"}),
		field.Time("updated_at").Default(time.Now).UpdateDefault(time.Now).SchemaType(map[string]string{dialect.Postgres: "timestamptz"}),
	}
}
func (OrganizationMember) Indexes() []ent.Index {
	return []ent.Index{index.Fields("organization_id", "user_id").Unique(), index.Fields("organization_id", "status"), index.Fields("user_id", "status")}
}
func (OrganizationMember) Edges() []ent.Edge {
	return []ent.Edge{edge.From("organization", Organization.Type).Ref("members").Field("organization_id").Unique().Required()}
}

type OrganizationInvitation struct{ ent.Schema }

func (OrganizationInvitation) Annotations() []entschema.Annotation {
	return []entschema.Annotation{emptyFieldsAnnotation(), entsql.Annotation{Table: "organization_invitations"}}
}
func (OrganizationInvitation) Fields() []ent.Field {
	return []ent.Field{
		field.Int64("organization_id"), field.String("email").MaxLen(255).NotEmpty(),
		field.String("role").MaxLen(20).Default("member"), field.String("status").MaxLen(20).Default("pending"),
		field.String("token_hash").MaxLen(64).NotEmpty().Unique(), field.Int64("invited_by"),
		field.Int64("accepted_by").Optional().Nillable(),
		field.Time("expires_at").SchemaType(map[string]string{dialect.Postgres: "timestamptz"}),
		field.Time("accepted_at").Optional().Nillable().SchemaType(map[string]string{dialect.Postgres: "timestamptz"}),
		field.Time("declined_at").Optional().Nillable().SchemaType(map[string]string{dialect.Postgres: "timestamptz"}),
		field.Time("revoked_at").Optional().Nillable().SchemaType(map[string]string{dialect.Postgres: "timestamptz"}),
		field.Time("issued_at").Default(time.Now).SchemaType(map[string]string{dialect.Postgres: "timestamptz"}),
		field.Time("created_at").Default(time.Now).Immutable().SchemaType(map[string]string{dialect.Postgres: "timestamptz"}),
		field.Time("updated_at").Default(time.Now).UpdateDefault(time.Now).SchemaType(map[string]string{dialect.Postgres: "timestamptz"}),
	}
}
func (OrganizationInvitation) Indexes() []ent.Index {
	return []ent.Index{index.Fields("organization_id", "email", "status"), index.Fields("organization_id", "status"), index.Fields("expires_at")}
}
func (OrganizationInvitation) Edges() []ent.Edge {
	return []ent.Edge{edge.From("organization", Organization.Type).Ref("invitations").Field("organization_id").Unique().Required()}
}
