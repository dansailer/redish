# Security Policy

## Supported versions

Only the latest released version of `redish` receives security fixes.

## Reporting a vulnerability

Please **do not** open a public issue, discussion or pull request for security problems.

Report them privately through GitHub's private vulnerability reporting: open the
repository's **Security** tab and click **Report a vulnerability**
(https://github.com/dansailer/redish/security/advisories/new). Only the maintainer
can see the report. Please include:

- a description of the issue and its impact,
- steps to reproduce or a proof of concept,
- the `redish -version` output and OS/arch.

You will get an acknowledgement within 5 working days. Fixes are released as a new patch version and noted in the release notes.

## Verifying releases

Release archives ship with `checksums.txt`, SPDX SBOMs and GitHub build provenance attestations.
`checksums.txt` is signed keyless with cosign using the GitHub Actions OIDC identity.

- Provenance: `gh attestation verify <archive> --repo dansailer/redish`
- Signature: `cosign verify-blob --bundle checksums.txt.sigstore.json --certificate-identity-regexp "^https://github.com/dansailer/redish/\\.github/workflows/release\\.yml@refs/tags/v" --certificate-oidc-issuer https://token.actions.githubusercontent.com checksums.txt`
