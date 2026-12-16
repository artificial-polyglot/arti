# Cloudflare Authentication

Access to the run and view Workers is controlled by Cloudflare Zero Trust Access. Users are
admitted by email address, and prove who they are by entering a six digit code sent to that
address. The Workers refuse any request that has no Access identity.

Who may sign in is kept in the configuration repository, not in the Cloudflare console:

- `operator.yaml`, `access.emails`: the operator's addresses, admitted to every customer.
- `customers/<name>.yaml`, `access`: that customer's addresses and email domains.

`article access push` creates or updates one Access policy and one Access application per
customer, both named `arti-<customer>`, for the customer's own hostnames. Run it after changing
those lists. It never deletes anything; an application it no longer needs, or one made by hand
for the same hostnames, is reported for the operator to remove in the Zero Trust dashboard.

The `workers.dev` hostnames are protected by each Worker's own Access setting, in the dashboard
under the Worker's Settings, Domains & Routes.

Set up once by hand: the Zero Trust team domain, and the one-time PIN login method. See
[README_SETUP.md](../../README_SETUP.md) and `cmd/article/SPEC.md` (3.5).
