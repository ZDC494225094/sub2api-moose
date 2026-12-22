-- A non-null local size pins the source on the node holding the sealed file.
-- Existing deliveries continue to read their primary object from RustFS.
ALTER TABLE gateway_log_archive_deliveries ADD COLUMN local_size_bytes BIGINT;
ALTER TABLE gateway_log_archive_deliveries ADD COLUMN local_file_name TEXT;

-- Preserve the original offsets only when the preview object was transformed.
CREATE TABLE gateway_log_archive_local_entries (
    bundle_id BIGINT NOT NULL REFERENCES gateway_log_archive_bundles(id) ON DELETE CASCADE,
    seq INTEGER NOT NULL,
    header_offset BIGINT NOT NULL,
    compressed_size BIGINT NOT NULL,
    uncompressed_size BIGINT NOT NULL,
    PRIMARY KEY (bundle_id, seq)
);
