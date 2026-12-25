# Signing the Windows packages

[Deutsch](../CODE-SIGNING.md) · **English**

The setup EXE and MSI are built for every version tag in GitHub Actions ([release.yml](../../.github/workflows/release.yml)). They are signed through
[SignPath](https://signpath.io); the private key is kept there and never in the repository. **As long as this is not set up, the
packages are unsigned.** The release text states which applies for every version.

## Verify

For everyone who has downloaded a package. In PowerShell in the download folder:

```powershell
Get-FileHash .\TALVIX-Setup-0.5.0.exe -Algorithm SHA256
Get-AuthenticodeSignature .\TALVIX-Setup-0.5.0.exe | Format-List Status, StatusMessage, SignerCertificate, TimeStamperCertificate
```

- The hash must match the entry in `SHA256SUMS` in the [release](https://github.com/Seven64/talvix/releases).
- For a signed package, `Status` is `Valid`. The publisher is the name in the certificate, so with a certificate from the
  SignPath Foundation it is “SignPath Foundation” and not TALVIX.
- `NotSigned` is only acceptable if the release text describes the package as unsigned. `HashMismatch` means it was changed: do not
  install it.

The checksum protects against damaged downloads. It is stored next to the package and does not prove the origin on its own. Even with a
signed package, SmartScreen may warn at first until Windows knows the publisher.

## Release process

1. Set the version in `client/package.json` and write the section `## [x.y.z] - date` in `CHANGELOG.md`. It becomes the release text.
2. Trial run: Actions, “Release”, “Run workflow”. Builds and checks everything, publishes nothing. With “signieren” (sign) the signing also runs.
3. Push the tag `vx.y.z`. If it does not match the version or the section is missing, the run aborts before building.
4. With signing set up, approve the request in SignPath. The run waits up to two hours.
5. The run checks signature, publisher and time stamp, installs, starts and removes both packages, and creates the release.

| Situation | Result |
|---|---|
| Secret is missing | warning in the run, unsigned packages, note in the release text |
| Secret is present, signing fails or is rejected | abort, no release |
| Release already exists | missing files are added; a file with different content causes an abort |

Files in the release: `TALVIX-Setup-x.y.z.exe`, `TALVIX-x.y.z.msi`, `SHA256SUMS`.

## Setup

### 1. Access to SignPath

Either your own subscription with your own certificate, or free of charge through the [SignPath Foundation](https://signpath.org) for free
software. The Foundation reviews the application; whether TALVIX will be accepted is open. Its
[terms](https://signpath.org/terms) are decisive; as of December 2026 they include:

- An OSI-approved license without commercial dual licensing. The AGPL 3.0 is approved.
- The project is maintained and has already been released in the form to be signed.
- Multi-factor authentication for everyone involved, on GitHub and SignPath.
- Every signature is approved by hand.
- The home page and the downloads carry a “Code signing policy”: thanks to SignPath.io and the SignPath Foundation, the people in each
  role (authors, reviewers, approvers) and a privacy note. The section is in the
  [README](../../README.en.md#code-signing-policy); for the downloads, the release text so far only refers to this page.
- Builds run only on runners provided by GitHub. The workflow meets this.

### 2. Project in SignPath

1. Add the predefined trusted build system “GitHub.com” to the organization and link it to the project.
2. Enter the repository `https://github.com/Seven64/talvix`.
3. Create an artifact configuration. GitHub delivers the packages as a ZIP:

   ```xml
   <artifact-configuration xmlns="http://signpath.io/artifact-configuration/v1">
     <zip-file>
       <pe-file path="TALVIX-Setup-*.exe">
         <authenticode-sign/>
       </pe-file>
       <msi-file path="TALVIX-*.msi">
         <authenticode-sign/>
       </msi-file>
     </zip-file>
   </artifact-configuration>
   ```

4. Create a signing policy, preferably with origin verification and only for tags `v*`. A signed trial run must then start on a tag.
5. Create a CI user with only the “Submitter” permission for this policy and generate its API token.

### 3. GitHub

Under Settings, “Secrets and variables”, Actions:

| Kind | Name | Content |
|---|---|---|
| Secret | `SIGNPATH_API_TOKEN` | token of the CI user |
| Variable | `SIGNPATH_ORGANIZATION_ID` | ID of the organization |
| Variable | `SIGNPATH_PROJECT_SLUG` | slug of the project |
| Variable | `SIGNPATH_SIGNING_POLICY_SLUG` | slug of the signing policy |
| Variable | `SIGNPATH_PUBLISHER` | name (CN) in the certificate, for example `SignPath Foundation`; the run compares it exactly |
| Variable, optional | `SIGNPATH_ARTIFACT_CONFIGURATION_SLUG` | only with several artifact configurations |

Also add a rule (Settings, Rules) that only maintainers may create tags `v*`. Start with a trial run with “signieren”.
A test certificate from SignPath does not pass the check because Windows does not trust it.

## Limits

- The process with SignPath has not yet run against the real service; access is missing.
- What is signed is the setup EXE and MSI themselves. The installed program `TALVIX ERP.exe` and the uninstaller remain unsigned.
- The server image and source code are not signed. The image is not published but built locally.
