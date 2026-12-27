# object-storage

A private, versioned, KMS-encrypted bucket for blobs: uploaded
documents, generated reports, build artifacts.

**AWS reference implementation:** S3, with public access blocked
unconditionally (see `main.tf`'s comment on why there is no toggle for
that) and server-side encryption always on, at minimum with the
account's default `aws/s3` managed key.

**Alternative implementation:** Google Cloud Storage or Azure Blob
Storage, behind the same `name` / `versioning_enabled` / `force_destroy`
/ `kms_key_arn` / `lifecycle_expiration_days` variable contract and the
same three outputs.
