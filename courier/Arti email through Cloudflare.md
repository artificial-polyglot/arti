# Email through Cloudflare Email Service

How Arti's email notifications (`email.go`) are sent through Cloudflare's SMTP server. Checked against Cloudflare's docs in December 2026.

There is no mailbox. The sender is only an address on a domain that Cloudflare may send for, so replies to it go nowhere.

## Who can be sent email

On the Workers Free plan, Cloudflare sends only to the account's verified destination addresses, free and without a daily limit. Each person must be added under Email Service, and must click the link in the email Cloudflare sends them. This list is separate from the Zero Trust sign-in lists, so add a person to both.

The Workers Paid plan can send to any address, so there the list would no longer limit the recipients.

## Setup in the Cloudflare dashboard

1. Email Service > Email Sending > Onboard Domain: `arti2.dev`. Cloudflare adds the DNS records.
2. Email Service > Email Routing > Destination Addresses: add each person. Each clicks the link they are sent.
3. Create an account API token with only the permission "Email Sending: Edit". It can send from every domain onboarded in the account.

## Secrets

Set each with `article secret set NAME`, then `article image set` puts them in the containers.

| Secret | Value |
| --- | --- |
| `SMTP_HOST_NAME` | `smtp.mx.cloudflare.net` |
| `SMTP_HOST_PORT` | `465` |
| `SMTP_USERNAME` | `api_token` (these words, not the token) |
| `SMTP_PASSWORD` | the token from step 3 |
| `SMTP_SENDER_EMAIL` | `noreply@arti2.dev` (any address on the onboarded domain works) |

## What is sent

- `email.go` sends no attachments. An email links to the run's compare report and to the page of all its files on the view page, where the reader signs in. So each person must be on the Zero Trust list too.
- The address of the view page is `ARTI_VIEW_URL`, which `article image set` sets from the customer's hostnames.
- Each recipient is sent a separate email, because Cloudflare refuses a whole message if one of its recipients is not verified.

## References

- SMTP: https://developers.cloudflare.com/email-service/api/send-emails/smtp/
- Destination addresses: https://developers.cloudflare.com/email-service/configuration/destination-addresses/
