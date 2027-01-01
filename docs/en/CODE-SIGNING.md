# Signing the Windows packages

[Deutsch](../CODE-SIGNING.md) · **English**

The setup EXE and MSI are built for every version tag in GitHub Actions ([release.yml](../../.github/workflows/release.yml)). They are signed through
[Azure Artifact Signing](https://learn.microsoft.com/azure/artifact-signing/); the private key is kept at Microsoft and never in the repository.
**As long as this is not set up, the packages are unsigned.** The release text states which applies for every version.

## Verify

For everyone who has downloaded a package. In PowerShell in the download folder:

```powershell
Get-FileHash .\TALVIX-Setup-0.7.0.exe -Algorithm SHA256
Get-AuthenticodeSignature .\TALVIX-Setup-0.7.0.exe | Format-List Status, StatusMessage, SignerCertificate, TimeStamperCertificate
```

- The hash must match the entry in `SHA256SUMS` in the [release](https://github.com/Seven64/talvix/releases).
- For a signed package, `Status` is `Valid`. The publisher is the name in the certificate, not necessarily “TALVIX”.
- `NotSigned` is only acceptable if the release text describes the package as unsigned. `HashMismatch` means it was changed: do not
  install it.

The checksum protects against damaged downloads. It is stored next to the package and does not prove the origin on its own. Even with a
signed package, SmartScreen may warn at first until Windows knows the publisher.

## Release process

1. Set the version in `client/package.json` and write the section `## [x.y.z] - date` in `CHANGELOG.md`. It becomes the release text.
2. Trial run: Actions, “Release”, “Run workflow”. Builds and checks everything, publishes nothing. With `test` the signing also runs, using a
   throwaway certificate. Do not pass on such packages.
3. Push the tag `vx.y.z`. If it does not match the version or the section is missing, the run aborts before building.
4. With signing set up, approve the run in GitHub (environment `signatur`).
5. The run signs the app, libraries, uninstaller, setup EXE and MSI. It then installs, starts and removes both packages, checks the signature
   and time stamp of every program file and the publisher, and creates the release.

| Situation | Result |
|---|---|
| Variable `AZURE_SIGNING_ACCOUNT` is missing | warning in the run, unsigned packages, note in the release text |
| Variable is present, signing fails or is rejected | abort, no release |
| Release already exists | missing files are added; a file with different content causes an abort |

Files in the release: `TALVIX-Setup-x.y.z.exe`, `TALVIX-x.y.z.msi`, `SHA256SUMS`.

## Setup

### 1. Azure

You need an Azure subscription and a business in a supported country. Microsoft accepts individuals only in the USA and Canada. Cost: about
10 US dollars per month; one account is enough for several projects. Free offers for open source projects are not available to TALVIX because
of its [license](LICENSING.md).

1. In the [Azure portal](https://portal.azure.com), register the resource provider `Microsoft.CodeSigning` for the subscription.
2. Create an “Artifact Signing Account”, for example in the region “West Europe”.
3. Give yourself the role “Artifact Signing Identity Verifier” and request a public validation for the organization under “Identity
   validations”. According to Microsoft this takes 1 to 30 business days.
4. Then create a certificate profile of the type “Public Trust”.

### 2. Sign-in for GitHub

1. Create an app registration in Microsoft Entra ID, without a secret.
2. Under “Certificates & secrets”, “Federated credentials”, add GitHub Actions: repository `Seven64/talvix`, entity type “Environment”, name
   `signatur`.
3. Give the app the role “Artifact Signing Certificate Profile Signer” on the certificate profile.

### 3. GitHub

Under Settings, Environments, create the environment `signatur`, allow only tags `v*` and add yourself as “Required reviewer”. Also add a rule
(Settings, Rules) that only maintainers may create tags `v*`. Under “Secrets and variables”, Actions, Variables:

| Variable | Content |
|---|---|
| `AZURE_CLIENT_ID` | application ID of the app registration |
| `AZURE_TENANT_ID` | directory ID |
| `AZURE_SIGNING_ENDPOINT` | address of the region, for West Europe `https://weu.codesigning.azure.net` |
| `AZURE_SIGNING_ACCOUNT` | name of the signing account. This variable turns signing on |
| `AZURE_SIGNING_PROFILE` | name of the certificate profile |
| `SIGNATUR_HERAUSGEBER` | name (CN) in the certificate; the run compares it exactly |

None of the values is secret. Without the sign-in from the environment `signatur`, nothing can be signed with them.

## Limits

- The process has not yet run against the real Azure service; the account is missing.
- The server image and source code are not signed. The image is not published but built locally.
