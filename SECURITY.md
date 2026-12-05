# Security Policy

English | [简体中文](SECURITY.zh-CN.md)

## Reporting a vulnerability

Do not open a public issue for a security problem. Use the private reporting form of GitHub Security Advisory ("Report a vulnerability") on this repository. It opens a private thread with the maintainers, and nothing you write there is published.

If the private form is not offered for this repository, open an issue that contains no technical detail and ask the maintainers for a private reporting channel. Keep the details out of the public thread until a channel exists.

Please keep a report private until maintainers publish an advisory. Do not paste the details into issues, discussions, pull requests or chat.

### What to keep out of a report

Even a private report should not carry live credentials or raw production data. Redact before you send:

- API keys, tokens, cookies, session identifiers, passwords, private keys, connection strings;
- internal hostnames, private addresses, and identifiers of clusters, buckets, topics or pipelines;
- unredacted logs, user records, database dumps, or configuration files that contain any of the above.

A report that carries a secret is a report that carries a leak. Say where the value lives and what it unlocks instead of sending the value.

### What a good report contains

- the affected version or commit, plus the deployment (operating system, database) when it matters;
- the steps to reproduce, and whether the issue needs a particular role or credential;
- the impact: what an attacker can read, change or run, and what access that requires;
- a suggested fix or mitigation, if you have one.

Maintainers acknowledge the report first, and then agree the fix and the disclosure with the reporter. Fixes normally ship in the next patch release.

## Preview bundles

A work order can carry a preview bundle. The platform accepts an uploaded archive, unpacks it, and later serves the files to a reviewer at a session URL that carries an opaque token. The served content runs in the browser of whoever opens that URL, so this surface is in scope. Reports about it are handled like any other vulnerability, for example an archive that escapes its directory while being unpacked, a served file that reaches outside the bundle, a session token that can be guessed or reused, or content that injects script into the reviewing session.

## Supported versions

Only the latest stable release and the default branch receive fixes. Older releases are not patched; upgrade to the current release instead of waiting for a fix.

## Deployment responsibility

This repository ships code, not credentials. A deployment owns its own secrets and is responsible for them:

- give the platform a least-privilege identity, and use short-lived credentials or a secret manager instead of files in the repository;
- keep local configuration out of version control, and check that `.gitignore` covers the files a deployment actually creates;
- rotate a credential immediately when it ever appears in a log, a screenshot or a report.
