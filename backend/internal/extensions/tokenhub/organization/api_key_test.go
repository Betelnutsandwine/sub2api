//go:build unit

package organization

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"testing"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/ent/enttest"
	"github.com/Wei-Shaw/sub2api/ent/schema/mixins"
	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
	_ "modernc.org/sqlite"
)

type organizationAPIKeySettingRepo struct{}

func (organizationAPIKeySettingRepo) Get(context.Context, string) (*Setting, error) {
	return nil, ErrSettingNotFound
}
func (organizationAPIKeySettingRepo) GetValue(_ context.Context, key string) (string, error) {
	if key == SettingKeyOrganizationEnabled {
		return "true", nil
	}
	return "", ErrSettingNotFound
}
func (organizationAPIKeySettingRepo) Set(context.Context, string, string) error { return nil }
func (organizationAPIKeySettingRepo) GetMultiple(context.Context, []string) (map[string]string, error) {
	return map[string]string{}, nil
}
func (organizationAPIKeySettingRepo) SetMultiple(context.Context, map[string]string) error {
	return nil
}
func (organizationAPIKeySettingRepo) GetAll(context.Context) (map[string]string, error) {
	return map[string]string{}, nil
}
func (organizationAPIKeySettingRepo) Delete(context.Context, string) error { return nil }

type organizationAPIKeyFixture struct {
	service      *OrganizationService
	client       *dbent.Client
	organization *dbent.Organization
	owner        *dbent.User
	admin        *dbent.User
	member       *dbent.User
	removed      *dbent.User
	outsider     *dbent.User
	group        *dbent.Group
}

func newOrganizationAPIKeyFixture(t *testing.T) *organizationAPIKeyFixture {
	t.Helper()
	ctx := context.Background()
	dsn := fmt.Sprintf("file:%s?mode=memory&cache=shared&_fk=1", strings.ReplaceAll(t.Name(), "/", "_"))
	db, err := sql.Open("sqlite", dsn)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	require.NoError(t, func() error { _, execErr := db.Exec("PRAGMA foreign_keys = ON"); return execErr }())

	driver := entsql.OpenDB(dialect.SQLite, db)
	client := enttest.NewClient(t, enttest.WithOptions(dbent.Driver(driver)))
	t.Cleanup(func() { _ = client.Close() })

	createUser := func(email, username string) *dbent.User {
		user, createErr := client.User.Create().SetEmail(email).SetUsername(username).SetPasswordHash("hash").SetStatus(StatusActive).Save(ctx)
		require.NoError(t, createErr)
		return user
	}
	owner := createUser("owner@example.com", "owner")
	admin := createUser("admin@example.com", "admin")
	member := createUser("member@example.com", "member")
	removed := createUser("removed@example.com", "removed")
	outsider := createUser("outsider@example.com", "outsider")

	organizationEntity, err := client.Organization.Create().SetName("Acme").SetCreatedBy(owner.ID).SetStatus(OrganizationStatusActive).Save(ctx)
	require.NoError(t, err)
	createMembership := func(userID int64, role, status string) {
		_, createErr := client.OrganizationMember.Create().SetOrganizationID(organizationEntity.ID).SetUserID(userID).SetRole(role).SetStatus(status).Save(ctx)
		require.NoError(t, createErr)
	}
	createMembership(owner.ID, OrganizationRoleOwner, OrganizationMemberActive)
	createMembership(admin.ID, OrganizationRoleAdmin, OrganizationMemberActive)
	createMembership(member.ID, OrganizationRoleMember, OrganizationMemberActive)
	createMembership(removed.ID, OrganizationRoleMember, OrganizationMemberRemoved)

	groupEntity, err := client.Group.Create().SetName("Standard").SetStatus(StatusActive).SetSubscriptionType(SubscriptionTypeStandard).SetIsExclusive(false).Save(ctx)
	require.NoError(t, err)

	settings := &SettingService{settingRepo: organizationAPIKeySettingRepo{}}
	apiKeys := &APIKeyService{cfg: &config.Config{}}
	return &organizationAPIKeyFixture{
		service:      NewOrganizationService(client, settings, apiKeys),
		client:       client,
		organization: organizationEntity,
		owner:        owner,
		admin:        admin,
		member:       member,
		removed:      removed,
		outsider:     outsider,
		group:        groupEntity,
	}
}

func TestOrganizationServiceCreateAPIKeyAssignment(t *testing.T) {
	ctx := context.Background()
	fx := newOrganizationAPIKeyFixture(t)

	created, err := fx.service.CreateAPIKey(ctx, fx.organization.ID, fx.admin.ID, CreateOrganizationAPIKeyInput{
		Name: "Member key", OwnerID: &fx.member.ID, GroupID: &fx.group.ID, Quota: 25,
	})
	require.NoError(t, err)
	require.Equal(t, fx.member.ID, created.UserID)
	require.Equal(t, fx.organization.ID, *created.OrganizationID)
	require.Equal(t, fx.group.ID, *created.GroupID)
	require.Equal(t, 25.0, created.Quota)

	ownerAssigned, err := fx.service.CreateAPIKey(ctx, fx.organization.ID, fx.owner.ID, CreateOrganizationAPIKeyInput{Name: "Admin key", OwnerID: &fx.admin.ID})
	require.NoError(t, err)
	require.Equal(t, fx.admin.ID, ownerAssigned.UserID)

	selfCreated, err := fx.service.CreateAPIKey(ctx, fx.organization.ID, fx.member.ID, CreateOrganizationAPIKeyInput{Name: "Self key", Quota: 5})
	require.NoError(t, err)
	require.Equal(t, fx.member.ID, selfCreated.UserID)

	_, err = fx.service.CreateAPIKey(ctx, fx.organization.ID, fx.member.ID, CreateOrganizationAPIKeyInput{Name: "Forbidden", OwnerID: &fx.admin.ID})
	require.ErrorIs(t, err, ErrOrganizationForbidden)
	_, err = fx.service.CreateAPIKey(ctx, fx.organization.ID, fx.admin.ID, CreateOrganizationAPIKeyInput{Name: "Outside", OwnerID: &fx.outsider.ID})
	require.ErrorIs(t, err, ErrOrganizationForbidden)
	_, err = fx.service.CreateAPIKey(ctx, fx.organization.ID, fx.admin.ID, CreateOrganizationAPIKeyInput{Name: "Removed", OwnerID: &fx.removed.ID})
	require.ErrorIs(t, err, ErrOrganizationForbidden)
}

func TestOrganizationServiceAdminManagesMemberAPIKey(t *testing.T) {
	ctx := context.Background()
	fx := newOrganizationAPIKeyFixture(t)
	key, err := fx.client.APIKey.Create().
		SetUserID(fx.member.ID).
		SetOrganizationID(fx.organization.ID).
		SetKey("sk-organization-admin-test").
		SetName("Managed key").
		SetStatus(StatusAPIKeyActive).
		SetQuota(10).
		SetQuotaUsed(4).
		Save(ctx)
	require.NoError(t, err)

	quota := 20.0
	updated, err := fx.service.UpdateAPIKey(ctx, fx.organization.ID, fx.admin.ID, key.ID, UpdateOrganizationAPIKeyInput{Quota: &quota})
	require.NoError(t, err)
	require.Equal(t, 20.0, updated.Quota)
	require.Equal(t, 4.0, updated.QuotaUsed)

	updated, err = fx.service.UpdateAPIKey(ctx, fx.organization.ID, fx.admin.ID, key.ID, UpdateOrganizationAPIKeyInput{ResetQuota: true})
	require.NoError(t, err)
	require.Zero(t, updated.QuotaUsed)

	_, err = fx.service.UpdateAPIKey(ctx, fx.organization.ID, fx.owner.ID, key.ID, UpdateOrganizationAPIKeyInput{GroupID: &fx.group.ID})
	require.NoError(t, err)

	_, err = fx.service.UpdateAPIKey(ctx, fx.organization.ID, fx.removed.ID, key.ID, UpdateOrganizationAPIKeyInput{Quota: &quota})
	require.ErrorIs(t, err, ErrOrganizationForbidden)
	_, err = fx.service.UpdateAPIKey(ctx, fx.organization.ID, fx.member.ID, key.ID, UpdateOrganizationAPIKeyInput{Quota: &quota})
	require.NoError(t, err)

	transferred, err := fx.service.TransferAPIKey(ctx, fx.organization.ID, fx.admin.ID, key.ID, fx.owner.ID)
	require.NoError(t, err)
	require.Equal(t, fx.owner.ID, transferred.UserID)
	require.Equal(t, StatusAPIKeyDisabled, transferred.Status)

	_, err = fx.service.UpdateAPIKey(ctx, fx.organization.ID, fx.member.ID, key.ID, UpdateOrganizationAPIKeyInput{Quota: &quota})
	require.ErrorIs(t, err, ErrOrganizationForbidden)
	_, err = fx.service.TransferAPIKey(ctx, fx.organization.ID, fx.member.ID, key.ID, fx.admin.ID)
	require.ErrorIs(t, err, ErrOrganizationForbidden)
}

func TestOrganizationServiceRemoveMemberDisablesAndDeletesOrganizationKeys(t *testing.T) {
	ctx := context.Background()
	fx := newOrganizationAPIKeyFixture(t)

	organizationKey, err := fx.client.APIKey.Create().
		SetUserID(fx.member.ID).
		SetOrganizationID(fx.organization.ID).
		SetKey("sk-removed-member-organization").
		SetName("Organization key").
		SetStatus(StatusAPIKeyActive).
		Save(ctx)
	require.NoError(t, err)
	personalKey, err := fx.client.APIKey.Create().
		SetUserID(fx.member.ID).
		SetKey("sk-removed-member-personal").
		SetName("Personal key").
		SetStatus(StatusAPIKeyActive).
		Save(ctx)
	require.NoError(t, err)
	otherMemberKey, err := fx.client.APIKey.Create().
		SetUserID(fx.admin.ID).
		SetOrganizationID(fx.organization.ID).
		SetKey("sk-other-member-organization").
		SetName("Other member key").
		SetStatus(StatusAPIKeyActive).
		Save(ctx)
	require.NoError(t, err)

	require.NoError(t, fx.service.RemoveMember(ctx, fx.organization.ID, fx.admin.ID, fx.member.ID))

	_, err = fx.client.APIKey.Get(ctx, organizationKey.ID)
	require.True(t, dbent.IsNotFound(err), "removed member's organization key must disappear from normal queries")
	deletedKey, err := fx.client.APIKey.Get(mixins.SkipSoftDelete(ctx), organizationKey.ID)
	require.NoError(t, err)
	require.Equal(t, StatusAPIKeyDisabled, deletedKey.Status)
	require.NotNil(t, deletedKey.DeletedAt)

	remainingPersonal, err := fx.client.APIKey.Get(ctx, personalKey.ID)
	require.NoError(t, err)
	require.Equal(t, StatusAPIKeyActive, remainingPersonal.Status)
	require.Nil(t, remainingPersonal.DeletedAt)

	remainingOrganization, err := fx.client.APIKey.Get(ctx, otherMemberKey.ID)
	require.NoError(t, err)
	require.Equal(t, StatusAPIKeyActive, remainingOrganization.Status)
	require.Nil(t, remainingOrganization.DeletedAt)
}
