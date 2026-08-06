package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	entschema "entgo.io/ent/schema"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

type TokenHubAPIKeyOwner struct{ ent.Schema }

func (TokenHubAPIKeyOwner) Annotations() []entschema.Annotation {
	return []entschema.Annotation{emptyFieldsAnnotation(), entsql.Annotation{Table: "tokenhub_api_key_owners"}}
}
func (TokenHubAPIKeyOwner) Fields() []ent.Field {
	return []ent.Field{field.Int64("api_key_id").Unique(), field.Int64("organization_id"), field.Time("created_at").Default(time.Now).Immutable(), field.Time("updated_at").Default(time.Now).UpdateDefault(time.Now)}
}
func (TokenHubAPIKeyOwner) Indexes() []ent.Index {
	return []ent.Index{index.Fields("organization_id", "api_key_id")}
}

type TokenHubUsageAttribution struct{ ent.Schema }

func (TokenHubUsageAttribution) Annotations() []entschema.Annotation {
	return []entschema.Annotation{emptyFieldsAnnotation(), entsql.Annotation{Table: "tokenhub_usage_attributions"}}
}
func (TokenHubUsageAttribution) Fields() []ent.Field {
	return []ent.Field{field.Int64("usage_log_id").Unique(), field.Int64("organization_id"), field.Time("created_at").Default(time.Now).Immutable()}
}
func (TokenHubUsageAttribution) Indexes() []ent.Index {
	return []ent.Index{index.Fields("organization_id", "usage_log_id")}
}

type TokenHubPaymentTarget struct{ ent.Schema }

func (TokenHubPaymentTarget) Annotations() []entschema.Annotation {
	return []entschema.Annotation{emptyFieldsAnnotation(), entsql.Annotation{Table: "tokenhub_payment_targets"}}
}
func (TokenHubPaymentTarget) Fields() []ent.Field {
	return []ent.Field{field.Int64("payment_order_id").Unique(), field.String("subject_namespace").MaxLen(32).Default("personal"), field.Int64("subject_id"), field.Time("created_at").Default(time.Now).Immutable(), field.Time("updated_at").Default(time.Now).UpdateDefault(time.Now)}
}
func (TokenHubPaymentTarget) Indexes() []ent.Index {
	return []ent.Index{index.Fields("subject_namespace", "subject_id", "payment_order_id")}
}

type TokenHubRedeemTarget struct{ ent.Schema }

func (TokenHubRedeemTarget) Annotations() []entschema.Annotation {
	return []entschema.Annotation{emptyFieldsAnnotation(), entsql.Annotation{Table: "tokenhub_redeem_targets"}}
}
func (TokenHubRedeemTarget) Fields() []ent.Field {
	return []ent.Field{field.Int64("redeem_code_id").Unique(), field.String("subject_namespace").MaxLen(32).Default("personal"), field.Int64("subject_id"), field.Time("created_at").Default(time.Now).Immutable(), field.Time("updated_at").Default(time.Now).UpdateDefault(time.Now)}
}

type TokenHubBatchImageOwner struct{ ent.Schema }

func (TokenHubBatchImageOwner) Annotations() []entschema.Annotation {
	return []entschema.Annotation{emptyFieldsAnnotation(), entsql.Annotation{Table: "tokenhub_batch_image_owners"}}
}
func (TokenHubBatchImageOwner) Fields() []ent.Field {
	return []ent.Field{field.Int64("batch_image_job_id").Unique(), field.Int64("organization_id"), field.Time("created_at").Default(time.Now).Immutable(), field.Time("updated_at").Default(time.Now).UpdateDefault(time.Now)}
}

type TokenHubSubscriptionPlanTarget struct{ ent.Schema }

func (TokenHubSubscriptionPlanTarget) Annotations() []entschema.Annotation {
	return []entschema.Annotation{emptyFieldsAnnotation(), entsql.Annotation{Table: "tokenhub_subscription_plan_targets"}}
}
func (TokenHubSubscriptionPlanTarget) Fields() []ent.Field {
	return []ent.Field{field.Int64("subscription_plan_id").Unique(), field.String("target_type").MaxLen(20).Default("personal"), field.Time("created_at").Default(time.Now).Immutable(), field.Time("updated_at").Default(time.Now).UpdateDefault(time.Now)}
}

type TokenHubUserProfile struct{ ent.Schema }

func (TokenHubUserProfile) Annotations() []entschema.Annotation {
	return []entschema.Annotation{emptyFieldsAnnotation(), entsql.Annotation{Table: "tokenhub_user_profiles"}}
}
func (TokenHubUserProfile) Fields() []ent.Field {
	return []ent.Field{field.Int64("user_id").Unique(), field.String("phone").MaxLen(32).Default(""), field.String("company").MaxLen(120).Default(""), field.String("preferred_language").MaxLen(20).Default("zh-CN"), field.String("ui_theme").MaxLen(20).Default("system"), field.Bool("call_anomaly_notify_enabled").Default(true), field.Bool("recharge_notify_enabled").Default(true), field.Bool("model_price_notify_enabled").Default(true), field.Bool("system_maintenance_notify_enabled").Default(true), field.Bool("api_security_notify_enabled").Default(true), field.Time("terms_confirmed_at").Optional().Nillable(), field.Time("privacy_confirmed_at").Optional().Nillable(), field.Time("platform_spec_confirmed_at").Optional().Nillable(), field.Time("created_at").Default(time.Now).Immutable(), field.Time("updated_at").Default(time.Now).UpdateDefault(time.Now)}
}
