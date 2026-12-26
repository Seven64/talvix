# Understanding and requesting a license

[Deutsch](../../LICENSING.md) · **English**

> [!WARNING]
> Draft. [LICENSE](../../LICENSE) and this page have not been reviewed by a lawyer and are not legal advice.

This page explains the [LICENSE](../../LICENSE). Only its German text is binding.

| Who | Terms |
|---|---|
| Individuals: self-hosting, learning, homelab | free of charge, no request needed |
| Companies, self-employed, public authorities, associations and other organizations | on request, against payment, also for tests |

The source code can be read by anyone (“source-available”). TALVIX is not open source software because the license restricts how it may
be used.

## May I …?

| Case | Allowed? |
|---|---|
| Install TALVIX at home and try it out | Yes |
| Run TALVIX in a homelab, also on a server I rent myself, only for me and my household | Yes |
| Learn accounting or ERP processes privately with TALVIX | Yes |
| Use TALVIX as a student for my own learning or a term paper | Yes |
| Read the source code and change it for myself | Yes |
| Pass an unmodified copy including the LICENSE to friends free of charge | Yes, for their private use |
| Fork it on GitHub and open a pull request | Yes, the LICENSE stays in the fork |
| Publish a modified version outside GitHub | No, only with approval |
| Provide TALVIX at a school or university for teaching or in a lab | On request, for the institution |
| Test TALVIX in a company, even briefly and with test data | On request, against payment |
| Use TALVIX only internally in a company | On request, against payment |
| Manage my business, practice or side job with it | On request, against payment |
| Use TALVIX in an association, also a non-profit one | On request, against payment |
| Use TALVIX in a public authority | On request, against payment |
| Set up, adapt or operate TALVIX for customers | On request, against payment |
| Offer TALVIX as a service on the internet (hosting, SaaS) | On request, against payment |
| Sell TALVIX or build it into a product | On request, against payment |

Your case is missing or unclear? Then ask before using it.

## Requesting a license

1. Open a [license request on GitHub](https://github.com/Seven64/talvix/issues/new?template=lizenzanfrage.yml). You need a GitHub account.
   The form is in German; you may answer in English.
2. **The issue is public.** Do not enter anything confidential: no private contact details, prices, contracts, credentials or business
   data. A general description is enough.
3. The rights holder (the owner of the GitHub account Seven64) replies and, if needed, agrees scope, price, terms and a confidential
   channel for details. There is no fixed response time.
4. **Use TALVIX only after explicit approval in text form.** No reply, a confirmation of receipt or a closed issue is not an approval.
5. Keep the approval. It applies only to the organization and the scope it names.

```text
We would like to use TALVIX.

Organization and type:       (e.g. trading company, association, university)
Purpose:                     (e.g. test, internal use, operation for customers)
Scope:                       (number of users, locations, installations)
Period:                      (from, to, or unlimited)
Changes to the source code:  (yes or no, which)
Passing on to third parties: (yes or no, to whom)

We are aware that use is subject to payment and that we may use TALVIX only after written approval.
```

## Your own responsibility in operation

- **Data protection:** whoever operates TALVIX is responsible for GDPR compliance, for example legal basis, access rights,
  deletion and information requests. License and approval say nothing about whether a particular use is lawful.
- **Accounting:** it is neither audited nor certified and does not replace a tax advisor.

## Third-party components

TALVIX uses components with their own licenses, see [THIRD_PARTY_NOTICES.md](../../THIRD_PARTY_NOTICES.md). During setup, Docker also
downloads images from other vendors, such as PostgreSQL, Redis and Caddy. Their terms apply to them. The image
`redis:7-alpine` currently contains Redis 7.4. According to [Redis](https://redis.io/legal/licenses/), this version is available under
either RSALv2 or SSPLv1.

## Contributions

With a pull request you grant the rights holder the rights in section 7 of the LICENSE. This allows the contribution to be used in
commercially licensed versions as well. You remain the author. If you do not want this, please do not submit a contribution.
