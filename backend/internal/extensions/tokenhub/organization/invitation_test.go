package organization

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"strings"
	"testing"
	"time"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/ent/enttest"
	"github.com/Wei-Shaw/sub2api/internal/config"
	tokenhubent "github.com/Wei-Shaw/sub2api/internal/extensions/tokenhub/ent"
	coreservice "github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
	_ "modernc.org/sqlite"
)

type organizationInvitationSettingRepo struct{}

func (organizationInvitationSettingRepo) Get(context.Context, string) (*coreservice.Setting, error) {
	return nil, coreservice.ErrSettingNotFound
}
func (organizationInvitationSettingRepo) GetValue(_ context.Context, key string) (string, error) {
	if key == coreservice.SettingKeyOrganizationEnabled {
		return "true", nil
	}
	return "", coreservice.ErrSettingNotFound
}
func (organizationInvitationSettingRepo) Set(context.Context, string, string) error { return nil }
func (organizationInvitationSettingRepo) GetMultiple(context.Context, []string) (map[string]string, error) {
	return map[string]string{}, nil
}
func (organizationInvitationSettingRepo) SetMultiple(context.Context, map[string]string) error {
	return nil
}
func (organizationInvitationSettingRepo) GetAll(context.Context) (map[string]string, error) {
	return map[string]string{}, nil
}
func (organizationInvitationSettingRepo) Delete(context.Context, string) error { return nil }

type organizationInvitationFixture struct {
	service      *OrganizationService
	client       *tokenhubent.Client
	core         *dbent.Client
	organization *tokenhubent.Organization
	owner        *dbent.User
	invitee      *dbent.User
	other        *dbent.User
}

func newOrganizationInvitationFixture(t *testing.T) *organizationInvitationFixture {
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
	tokenhubClient := tokenhubent.NewClient(tokenhubent.Driver(driver))
	require.NoError(t, tokenhubClient.Schema.Create(ctx))

	createUser := func(email, username string, verified bool) *dbent.User {
		userEntity, createErr := client.User.Create().SetEmail(email).SetUsername(username).SetPasswordHash("hash").SetStatus(coreservice.StatusActive).Save(ctx)
		require.NoError(t, createErr)
		if verified {
			_, createErr = client.AuthIdentity.Create().SetUserID(userEntity.ID).SetProviderType("email").SetProviderKey("email").SetProviderSubject(strings.ToLower(email)).SetVerifiedAt(time.Now()).Save(ctx)
			require.NoError(t, createErr)
		}
		return userEntity
	}
	owner := createUser("owner@example.com", "owner", true)
	invitee := createUser("invitee@example.com", "invitee", true)
	other := createUser("other@example.com", "other", true)
	organizationEntity, err := tokenhubClient.Organization.Create().SetName("Acme").SetCreatedBy(owner.ID).SetStatus(OrganizationStatusActive).SetMaxMembers(4).Save(ctx)
	require.NoError(t, err)
	_, err = tokenhubClient.OrganizationMember.Create().SetOrganizationID(organizationEntity.ID).SetUserID(owner.ID).SetRole(OrganizationRoleOwner).SetStatus(OrganizationMemberActive).Save(ctx)
	require.NoError(t, err)

	settings := coreservice.NewSettingService(organizationInvitationSettingRepo{}, &config.Config{})
	return &organizationInvitationFixture{
		service: NewOrganizationService(tokenhubClient, client, settings, nil), client: tokenhubClient, core: client,
		organization: organizationEntity, owner: owner, invitee: invitee, other: other,
	}
}

func (fx *organizationInvitationFixture) createInvitation(t *testing.T, userEntity *dbent.User, expiresAt time.Time) (*tokenhubent.OrganizationInvitation, string) {
	t.Helper()
	raw := fmt.Sprintf("token-%d-%d", userEntity.ID, time.Now().UnixNano())
	sum := sha256.Sum256([]byte(raw))
	inv, err := fx.client.OrganizationInvitation.Create().
		SetOrganizationID(fx.organization.ID).
		SetEmail(userEntity.Email).
		SetRole(OrganizationRoleMember).
		SetStatus(OrganizationInvitationPending).
		SetTokenHash(hex.EncodeToString(sum[:])).
		SetInvitedBy(fx.owner.ID).
		SetExpiresAt(expiresAt).
		Save(context.Background())
	require.NoError(t, err)
	return inv, raw
}

func TestOrganizationInvitationRecipientDeclinesAndCanBeReinvited(t *testing.T) {
	ctx := context.Background()
	fx := newOrganizationInvitationFixture(t)
	created, err := fx.service.Invite(ctx, fx.organization.ID, fx.owner.ID, fx.invitee.Email, OrganizationRoleMember)
	require.NoError(t, err)
	require.NotEmpty(t, created.Token)

	items, total, err := fx.service.ListMyInvitations(ctx, fx.invitee.ID, OrganizationInvitationListParams{Page: 1, PageSize: 20})
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	require.Len(t, items, 1)
	require.Equal(t, "Acme", items[0].OrganizationName)
	require.Equal(t, "owner", items[0].InviterName)

	preview, err := fx.service.GetMyInvitationByToken(ctx, fx.invitee.ID, created.Token)
	require.NoError(t, err)
	require.Equal(t, created.ID, preview.ID)
	_, err = fx.service.GetMyInvitationByToken(ctx, fx.other.ID, created.Token)
	require.ErrorIs(t, err, ErrOrganizationInvitationEmail)

	result, err := fx.service.RespondToInvitation(ctx, fx.invitee.ID, created.ID, "decline")
	require.NoError(t, err)
	require.Equal(t, OrganizationInvitationDeclined, result.Invitation.Status)
	require.NotNil(t, result.Invitation.DeclinedAt)
	memberCount, err := fx.client.OrganizationMember.Query().Count(ctx)
	require.NoError(t, err)
	require.Equal(t, 1, memberCount)

	second, err := fx.service.Invite(ctx, fx.organization.ID, fx.owner.ID, fx.invitee.Email, OrganizationRoleMember)
	require.NoError(t, err)
	require.NotEqual(t, created.ID, second.ID)
}

func TestOrganizationInvitationRecipientAcceptsAndCannotRepeat(t *testing.T) {
	ctx := context.Background()
	fx := newOrganizationInvitationFixture(t)
	inv, _ := fx.createInvitation(t, fx.invitee, time.Now().Add(time.Hour))

	result, err := fx.service.RespondToInvitation(ctx, fx.invitee.ID, inv.ID, "accept")
	require.NoError(t, err)
	require.NotNil(t, result.Organization)
	require.Equal(t, fx.organization.ID, result.Organization.ID)
	require.Equal(t, OrganizationInvitationAccepted, result.Invitation.Status)
	membership, err := fx.client.OrganizationMember.Query().All(ctx)
	require.NoError(t, err)
	require.Len(t, membership, 2)

	_, err = fx.service.RespondToInvitation(ctx, fx.invitee.ID, inv.ID, "accept")
	require.ErrorIs(t, err, ErrOrganizationInvitationInvalid)
}

func TestOrganizationInvitationLegacyTokenAcceptanceRemainsSupported(t *testing.T) {
	ctx := context.Background()
	fx := newOrganizationInvitationFixture(t)
	inv, raw := fx.createInvitation(t, fx.invitee, time.Now().Add(time.Hour))

	organizationView, err := fx.service.AcceptInvitation(ctx, fx.invitee.ID, raw)
	require.NoError(t, err)
	require.Equal(t, fx.organization.ID, organizationView.ID)
	updated, err := fx.client.OrganizationInvitation.Get(ctx, inv.ID)
	require.NoError(t, err)
	require.Equal(t, OrganizationInvitationAccepted, updated.Status)
}

func TestOrganizationInvitationListExpiresStaleInvitations(t *testing.T) {
	ctx := context.Background()
	fx := newOrganizationInvitationFixture(t)
	inv, _ := fx.createInvitation(t, fx.invitee, time.Now().Add(-time.Minute))

	items, total, err := fx.service.ListMyInvitations(ctx, fx.invitee.ID, OrganizationInvitationListParams{Page: 1, PageSize: 20})
	require.NoError(t, err)
	require.Empty(t, items)
	require.Zero(t, total)
	updated, err := fx.client.OrganizationInvitation.Get(ctx, inv.ID)
	require.NoError(t, err)
	require.Equal(t, OrganizationInvitationExpired, updated.Status)
}

func TestOrganizationInvitationRequiresMatchingVerifiedPrimaryEmail(t *testing.T) {
	ctx := context.Background()
	fx := newOrganizationInvitationFixture(t)
	unverified, err := fx.core.User.Create().SetEmail("unverified@example.com").SetUsername("unverified").SetPasswordHash("hash").SetStatus(coreservice.StatusActive).Save(ctx)
	require.NoError(t, err)
	fx.createInvitation(t, unverified, time.Now().Add(time.Hour))

	_, _, err = fx.service.ListMyInvitations(ctx, unverified.ID, OrganizationInvitationListParams{})
	require.Error(t, err)
}

func TestOrganizationInvitationRejectsInactiveOrFullOrganization(t *testing.T) {
	ctx := context.Background()
	t.Run("inactive", func(t *testing.T) {
		fx := newOrganizationInvitationFixture(t)
		inv, _ := fx.createInvitation(t, fx.invitee, time.Now().Add(time.Hour))
		_, err := fx.client.Organization.UpdateOneID(fx.organization.ID).SetStatus(OrganizationStatusSuspended).Save(ctx)
		require.NoError(t, err)
		_, err = fx.service.RespondToInvitation(ctx, fx.invitee.ID, inv.ID, "accept")
		require.ErrorIs(t, err, ErrOrganizationInactive)
	})
	t.Run("full", func(t *testing.T) {
		fx := newOrganizationInvitationFixture(t)
		inv, _ := fx.createInvitation(t, fx.invitee, time.Now().Add(time.Hour))
		_, err := fx.client.Organization.UpdateOneID(fx.organization.ID).SetMaxMembers(1).Save(ctx)
		require.NoError(t, err)
		_, err = fx.service.RespondToInvitation(ctx, fx.invitee.ID, inv.ID, "accept")
		require.ErrorIs(t, err, ErrOrganizationSeatLimit)
	})
}

func TestOrganizationInvitationRestoresRemovedMemberAndRejectsRevokedInvitation(t *testing.T) {
	ctx := context.Background()
	t.Run("restores removed member", func(t *testing.T) {
		fx := newOrganizationInvitationFixture(t)
		membership, err := fx.client.OrganizationMember.Create().SetOrganizationID(fx.organization.ID).SetUserID(fx.invitee.ID).SetRole(OrganizationRoleMember).SetStatus(OrganizationMemberRemoved).SetRemovedAt(time.Now()).Save(ctx)
		require.NoError(t, err)
		inv, _ := fx.createInvitation(t, fx.invitee, time.Now().Add(time.Hour))
		_, err = fx.service.RespondToInvitation(ctx, fx.invitee.ID, inv.ID, "accept")
		require.NoError(t, err)
		updated, err := fx.client.OrganizationMember.Get(ctx, membership.ID)
		require.NoError(t, err)
		require.Equal(t, OrganizationMemberActive, updated.Status)
		require.Nil(t, updated.RemovedAt)
	})
	t.Run("revoked invitation", func(t *testing.T) {
		fx := newOrganizationInvitationFixture(t)
		inv, _ := fx.createInvitation(t, fx.invitee, time.Now().Add(time.Hour))
		_, err := fx.client.OrganizationInvitation.UpdateOneID(inv.ID).SetStatus(OrganizationInvitationRevoked).SetRevokedAt(time.Now()).Save(ctx)
		require.NoError(t, err)
		_, err = fx.service.RespondToInvitation(ctx, fx.invitee.ID, inv.ID, "decline")
		require.ErrorIs(t, err, ErrOrganizationInvitationInvalid)
	})
}

func TestOrganizationInvitationRejectsInvalidResponseAction(t *testing.T) {
	fx := newOrganizationInvitationFixture(t)
	_, err := fx.service.RespondToInvitation(context.Background(), fx.invitee.ID, 1, "ignore")
	require.Error(t, err)
}
