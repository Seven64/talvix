# Understanding the license

[Deutsch](../../LICENSING.md) · **English**

TALVIX is free software (open source) under the **GNU Affero General Public License, version 3** (SPDX: `AGPL-3.0-only`).
Individuals, companies, the self-employed, public authorities, associations and educational institutions may use TALVIX free of
charge, including commercially. No request or approval is needed.

Copyright (C) 2026 the owner of the GitHub account [Seven64](https://github.com/Seven64) and contributors.

This page explains the license in short form and is not legal advice. Only the English text in [LICENSE](../../LICENSE) is binding.

## May I …?

| Case | Allowed? |
|---|---|
| Use TALVIX privately, in a homelab or for learning | Yes |
| Test TALVIX in a company and use it in production | Yes |
| Use TALVIX in a public authority, association, school or university | Yes |
| Modify the source code and run the modified version internally only | Yes. Anyone who uses it over the network must be able to get its source code |
| Set up, adapt or operate TALVIX for customers, including for payment | Yes, with the obligations below |
| Offer TALVIX as a service on the internet (hosting, SaaS) | Yes, with the obligations below |
| Redistribute or sell TALVIX, modified or not | Yes, under the AGPL and with source code |
| Build TALVIX into a product whose source code stays closed, and distribute that product | No, the combined work must be under the AGPL |

## Obligations

Anyone who only runs an **unmodified** version themselves has no special obligations. Otherwise, the main points are:

- **Redistribution:** the license text and copyright notices are kept. Recipients get the complete corresponding source code
  under the AGPL (sections 4 to 6).
- **Modifications:** modified versions must be marked as modified and are also under the AGPL when distributed (section 5).
- **Network operation:** anyone running a modified version prominently offers the source code of that version, free of charge, to
  everyone who uses it over a network (section 13).

Your own business data, documents and reports are not covered by the license.

## Older versions

The AGPL applies from version 0.4.1. Nothing changes for versions published earlier:

- **0.4.0** comes with its own license, which companies and other organizations may use only after approval.
- **0.2.0 to 0.3.0** were published without a license.

Companies should therefore use version 0.4.1 or later.

## Your own responsibility in operation

- **Warranty and liability:** TALVIX is provided without warranty to the extent permitted by law (sections 15 to 17). There is no
  entitlement to maintenance, updates or support.
- **Data protection:** whoever operates TALVIX is responsible for GDPR compliance, for example legal basis, access rights,
  deletion and information requests.
- **Accounting:** it is neither audited nor certified and does not replace a tax advisor.

## Name and logo

The license concerns the copyright in the code. It does not grant any trademark rights.

## Third-party components

TALVIX uses components with their own licenses, see [THIRD_PARTY_NOTICES.md](../../THIRD_PARTY_NOTICES.md). During setup, Docker also
downloads images from other vendors, such as PostgreSQL, Redis and Caddy. Their terms apply to them. The image
`redis:7-alpine` currently contains Redis 7.4. According to [Redis](https://redis.io/legal/licenses/), this version is available under
either RSALv2 or SSPLv1.

## Contributions

Contributions are published under the AGPL like the rest of TALVIX. As before, the following also applies: with a pull request you grant
the rights holder (the owner of the GitHub account Seven64) the non-exclusive, royalty-free right, unlimited in time and territory,
to use, modify, distribute and make publicly available the contribution as part of TALVIX, and also to license it under other
terms, including commercially. You remain the author.

You confirm that you are entitled to make the contribution, and you name third-party parts and their licenses. If you do not want
this, please do not submit a contribution.
