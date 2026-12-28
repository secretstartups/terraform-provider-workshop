# Note: secret and expires_in_days can never be recovered by import — the
# API only returns the raw secret once, at creation. The imported resource's
# secret stays null until the next full re-create.
terraform import workshop_api_token.ci 00000000-0000-0000-0000-000000000000
