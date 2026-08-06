package schema

import (
	"fmt"
	"time"

	"entgo.io/ent"
	"entgo.io/ent/dialect"
	"entgo.io/ent/dialect/entsql"
	entschema "entgo.io/ent/schema"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

type OrganizationAllowedGroup struct{ ent.Schema }

func (OrganizationAllowedGroup) Annotations() []entschema.Annotation {
	return []entschema.Annotation{emptyFieldsAnnotation(), entsql.Annotation{Table: "organization_allowed_groups"}, field.ID("organization_id", "group_id")}
}
func (OrganizationAllowedGroup) Fields() []ent.Field {
	return []ent.Field{field.Int64("organization_id"), field.Int64("group_id"), field.Time("created_at").Default(time.Now).Immutable().SchemaType(map[string]string{dialect.Postgres: "timestamptz"})}
}
func (OrganizationAllowedGroup) Indexes() []ent.Index { return []ent.Index{index.Fields("group_id")} }
func (OrganizationAllowedGroup) Edges() []ent.Edge {
	return []ent.Edge{edge.From("organization", Organization.Type).Ref("allowed_groups").Field("organization_id").Unique().Required()}
}

type OrganizationSubscription struct{ ent.Schema }

func (OrganizationSubscription) Annotations() []entschema.Annotation {
	return []entschema.Annotation{emptyFieldsAnnotation(), entsql.Annotation{Table: "organization_subscriptions"}}
}
func (OrganizationSubscription) Fields() []ent.Field {
	decimal := map[string]string{dialect.Postgres: "decimal(20,10)"}
	return []ent.Field{
		field.Int64("organization_id"), field.Int64("group_id"),
		field.Time("starts_at").SchemaType(map[string]string{dialect.Postgres: "timestamptz"}), field.Time("expires_at").SchemaType(map[string]string{dialect.Postgres: "timestamptz"}),
		field.String("status").MaxLen(20).Default("active"),
		field.Time("daily_window_start").Optional().Nillable(), field.Time("weekly_window_start").Optional().Nillable(), field.Time("monthly_window_start").Optional().Nillable(),
		field.Float("daily_usage_usd").SchemaType(decimal).Default(0), field.Float("weekly_usage_usd").SchemaType(decimal).Default(0), field.Float("monthly_usage_usd").SchemaType(decimal).Default(0),
		field.Int64("assigned_by").Optional().Nillable(), field.Time("assigned_at").Default(time.Now),
		field.Time("created_at").Default(time.Now).Immutable(), field.Time("updated_at").Default(time.Now).UpdateDefault(time.Now), field.Time("deleted_at").Optional().Nillable(),
	}
}
func (OrganizationSubscription) Indexes() []ent.Index {
	return []ent.Index{index.Fields("organization_id", "group_id"), index.Fields("organization_id", "status", "expires_at"), index.Fields("deleted_at")}
}
func (OrganizationSubscription) Edges() []ent.Edge {
	return []ent.Edge{edge.From("organization", Organization.Type).Ref("subscriptions").Field("organization_id").Unique().Required()}
}

type OrganizationMemberMonthlyUsage struct{ ent.Schema }

func (OrganizationMemberMonthlyUsage) Annotations() []entschema.Annotation {
	return []entschema.Annotation{emptyFieldsAnnotation(), entsql.Annotation{Table: "organization_member_monthly_usage"}}
}
func (OrganizationMemberMonthlyUsage) Fields() []ent.Field {
	return []ent.Field{field.Int64("organization_id"), field.Int64("user_id"), field.Time("month_start").SchemaType(map[string]string{dialect.Postgres: "date"}), field.Float("used_usd").SchemaType(map[string]string{dialect.Postgres: "decimal(20,10)"}).Default(0), field.Time("created_at").Default(time.Now).Immutable(), field.Time("updated_at").Default(time.Now).UpdateDefault(time.Now)}
}
func (OrganizationMemberMonthlyUsage) Indexes() []ent.Index {
	return []ent.Index{index.Fields("organization_id", "user_id", "month_start").Unique(), index.Fields("organization_id", "month_start")}
}
func (OrganizationMemberMonthlyUsage) Edges() []ent.Edge {
	return []ent.Edge{edge.From("organization", Organization.Type).Ref("member_monthly_usage").Field("organization_id").Unique().Required()}
}

type OrganizationPlatformQuota struct{ ent.Schema }

func (OrganizationPlatformQuota) Annotations() []entschema.Annotation {
	return []entschema.Annotation{emptyFieldsAnnotation(), entsql.Annotation{Table: "organization_platform_quotas"}}
}
func (OrganizationPlatformQuota) Fields() []ent.Field {
	decimal := map[string]string{dialect.Postgres: "decimal(20,10)"}
	return []ent.Field{
		field.Int64("organization_id"), field.String("platform").MaxLen(32).Validate(func(value string) error {
			switch value {
			case "anthropic", "openai", "gemini", "antigravity", "grok":
				return nil
			default:
				return fmt.Errorf("platform %q is not allowed", value)
			}
		}),
		field.Float("daily_limit_usd").Optional().Nillable().SchemaType(decimal), field.Float("weekly_limit_usd").Optional().Nillable().SchemaType(decimal), field.Float("monthly_limit_usd").Optional().Nillable().SchemaType(decimal),
		field.Float("daily_usage_usd").Default(0).SchemaType(decimal), field.Float("weekly_usage_usd").Default(0).SchemaType(decimal), field.Float("monthly_usage_usd").Default(0).SchemaType(decimal),
		field.Time("daily_window_start").Optional().Nillable(), field.Time("weekly_window_start").Optional().Nillable(), field.Time("monthly_window_start").Optional().Nillable(),
		field.Time("created_at").Default(time.Now).Immutable(), field.Time("updated_at").Default(time.Now).UpdateDefault(time.Now), field.Time("deleted_at").Optional().Nillable(),
	}
}
func (OrganizationPlatformQuota) Indexes() []ent.Index {
	return []ent.Index{index.Fields("organization_id", "platform").Unique().Annotations(entsql.IndexWhere("deleted_at IS NULL")), index.Fields("organization_id")}
}
func (OrganizationPlatformQuota) Edges() []ent.Edge {
	return []ent.Edge{edge.From("organization", Organization.Type).Ref("platform_quotas").Field("organization_id").Unique().Required()}
}
