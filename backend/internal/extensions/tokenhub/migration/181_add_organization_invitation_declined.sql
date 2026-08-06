-- Allow invitees to explicitly decline an enterprise invitation.
ALTER TABLE organization_invitations
    ADD COLUMN IF NOT EXISTS declined_at TIMESTAMPTZ;

ALTER TABLE organization_invitations
    DROP CONSTRAINT IF EXISTS organization_invitations_status_check;

ALTER TABLE organization_invitations
    ADD CONSTRAINT organization_invitations_status_check
    CHECK (status IN ('pending', 'accepted', 'declined', 'revoked', 'expired'));
