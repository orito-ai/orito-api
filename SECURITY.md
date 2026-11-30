# Security Policy

## Reporting a vulnerability

Please don't report security vulnerabilities through public GitHub issues, discussions or pull
requests.

Report them privately through GitHub's private vulnerability reporting instead:

1. Go to the [Security tab](https://github.com/orito-ai/orito-api/security) of this repository.
2. Click **Report a vulnerability**, or open
   [the advisory form](https://github.com/orito-ai/orito-api/security/advisories/new) directly.
3. Fill in the form and submit it.

Only you and the maintainers of this repository can see the report. GitHub's documentation
describes the process:
[Privately reporting a security vulnerability](https://docs.github.com/en/code-security/security-advisories/guidance-on-reporting-and-writing-information-about-vulnerabilities/privately-reporting-a-security-vulnerability).

A useful report includes:

- the affected component (for example `orito-sdkgen`, `orito-mock`, the schema or the contract)
  and the release version or commit;
- a description of the issue and its impact;
- steps to reproduce it, or a proof of concept;
- a suggested fix, if you have one.

We will acknowledge your report, keep you informed while we investigate and fix it, and credit
you in the published advisory unless you would rather stay anonymous.

## Scope

This policy covers this repository: the schema, the contract, the generated code that
`orito-sdkgen` produces, and the `orito-sdkgen` and `orito-mock` commands.

If you aren't sure whether an issue belongs here or in one of the SDKs, report it here anyway and
we will route it.

## Supported versions

This project is pre-release (see the [README](README.md)). Security fixes go into the next
release only; earlier versions are not patched. Releases are immutable, so a fix always comes as
a new version.
