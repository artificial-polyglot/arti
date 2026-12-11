# Email through Cloudflare Email Service

Notes for sending Arti's email notifications (`email.go`) through Cloudflare's SMTP server. This is not set up yet. It waits on the decision about where Arti will run in production. The domain will possibly be `arti2.dev`.

Written December 2026. Cloudflare Email Sending was still in beta then, so check the current Cloudflare docs before setting it up.

## Cloudflare SMTP settings

| Setting | Value |
| --- | --- |
| Host | `smtp.mx.cloudflare.net` |
| Port | 465 (implicit TLS, not STARTTLS) |
| Auth | PLAIN or LOGIN |
| Username | the literal string `api_token` |
| Password | a Cloudflare API token |

SMTP submission entered beta on June 8, 2026. Email Sending itself entered public beta on April 16, 2026.

## Prerequisites

- The sending domain (e.g. `arti2.dev`) must be onboarded in the Cloudflare dashboard under Email Service → Email Sending.
- Plan:
- Workers Free plan: mail can be sent only to verified destination addresses in the Cloudflare account. This may be enough if `NotifyOk` / `NotifyErr` recipients are a small, known group; verify each of their addresses.
- Workers Paid plan: required to send to arbitrary addresses.
- New accounts start with a low daily sending quota that rises as sending reputation builds.
- Email Sending is for transactional mail only. Arti's notifications qualify.

## Security

A Cloudflare API token used for SMTP can send from every domain onboarded in the account. Create a token for Arti that has only the email-sending permission, separate from `CLOUDFLARE_API_TOKEN`.

## What already works in email.go

- `gomail.NewDialer` enables implicit TLS automatically when the port is 465.
- gomail authenticates with PLAIN, which Cloudflare accepts.
- Host, port, sender and password are read from the `SMTP_*` secrets via `utility/secret`.

## Required code change: SMTP username

`GoMailSendMail` currently calls

```go
d := gomail.NewDialer(smtpHost, smtpPort, senderEmail, password)
```

which uses the sender address as the SMTP username. Cloudflare requires the username `api_token`, so login would fail. Add an optional `SMTP_USERNAME` secret that falls back to the sender address, so other SMTP providers keep working unchanged:

```go
// utility/secret/secret.go: add to the const block, and add SMTPUsername to Names
SMTPUsername = "SMTP_USERNAME"

// courier/email.go
username := secret.Get(secret.SMTPUsername)
if username == "" {
    username = senderEmail
}
d := gomail.NewDialer(smtpHost, smtpPort, username, password)
```

Also add `SMTP_USERNAME` to the secrets table in `README_SETUP.md`.

## Settings to supply (RunPod / host environment, or Keychain / Credential Manager)

| Secret | Value |
| --- | --- |
| `SMTP_HOST_NAME` | `smtp.mx.cloudflare.net` |
| `SMTP_HOST_PORT` | `465` |
| `SMTP_USERNAME` | `api_token` |
| `SMTP_PASSWORD` | the email-only Cloudflare API token |
| `SMTP_SENDER_EMAIL` | an address on the onboarded domain, e.g. `arti@arti2.dev` |

## Attachments and output delivery

`GoMailSendMail` zips the output files and attaches the zip only when it is under 2 MB. Larger outputs are dropped silently, and the success message lists only bucket and key names for `.html` files. Consider adding presigned R2 links for the output files (in `arti-output`) to `successMsg`, so recipients can reach reports of any size. This also keeps messages small, which helps sending reputation.

## References

- Cloudflare changelog, "Authenticated SMTP submission now available in beta" (2026-06-08): https://developers.cloudflare.com/changelog/post/2026-06-08-smtp-submission/