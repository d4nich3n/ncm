# Publish NCM to your GitHub account

## 1. Create the repository

Open https://github.com/new in your own account. Repository name: `ncm`.
Start with **Private** for internal Data Center use. If you later want it
public, review source, release binaries and licensing before making it public.
Do not initialize the new repository with another README, gitignore or license:
this package already has the source README and gitignore. Leave the repo empty.

Suggested description:

> Agentless network connectivity monitoring for Data Centers and NOC operations.

Do not add credentials or database backups to the repository.

## 2. Push from your PC (Git Bash on Windows, terminal on Linux)

Extract the GitHub-ready ZIP. Enter the extracted `ncm` directory,
which must directly contain README.md, linux, windows and docker.

```bash
cd ncm
git init -b main
git add .
git status
git commit -m "Initial NCM release v0.10.3"
git remote add origin https://github.com/YOUR_USERNAME/ncm.git
git push -u origin main
```

Replace YOUR_USERNAME with your actual GitHub username.
If Git asks for an identity, configure your preferred name/email using
`git config user.name` and `git config user.email` in this repository.
If authentication is required, use Git Credential Manager or GitHub CLI
(`gh auth login`); do not place an access token in a remote URL or paste
one into chat. Do not force-push to an existing repository with history.
If you already have a repository, inspect its existing branches before uploading.

## 3. Create a release (separate from source control)

After the first push and review, label a stable source revision with a tag:

```bash
git tag -a v0.10.3 -m "NCM v0.10.3"
git push origin v0.10.3
```

On the repository's **Releases** page, choose this tag, add installation notes,
and attach installers as release assets. Build from the sanitized repository
before any public release; previously generated installers contain old sample
internal addresses in their embedded UI. Use checksums from each new build.
Use the appropriate release versions per platform. Do not commit installer ZIPs,
DEBs or EXEs to the source tree. Do not upload old source packages containing
environment-specific examples to a public repository.

## 4. Maintenance

Work in the relevant platform folder, run its tests, and commit related changes.
Use GitHub issues for bugs/features without including sensitive addresses,
credentials or logs. Avoid duplicated platform changes by reviewing whether a
fix also applies to the other two source trees. A unified implementation can
be developed later as an explicit refactoring task.
