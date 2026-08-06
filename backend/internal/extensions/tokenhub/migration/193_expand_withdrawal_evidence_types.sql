ALTER TABLE tokenhub_withdrawal_evidence
    DROP CONSTRAINT IF EXISTS tokenhub_withdrawal_evidence_type_chk;

ALTER TABLE tokenhub_withdrawal_evidence
    ADD CONSTRAINT tokenhub_withdrawal_evidence_type_chk
    CHECK (media_type IN (
        'image/jpeg', 'image/png', 'image/gif', 'image/webp', 'image/bmp', 'image/tiff',
        'image/avif', 'image/heic', 'image/heif', 'application/pdf'
    ));
