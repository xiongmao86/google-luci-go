# LUCI Bisection

LUCI Bisection (formerly GoFindit) is the culprit finding service for compile and test failures for Chrome Browser.

This is the rewrite in Golang of the Python2 version of Findit (findit-for-me.appspot.com).

## Local Development

To run the server locally, firstly you need to authenticate
```
gcloud config set project chops-gofindit-dev
gcloud auth application-default login
```
and
```
luci-auth login -scopes "https://www.googleapis.com/auth/cloud-platform https://www.googleapis.com/auth/userinfo.email"
```

### Building the Frontend

In another terminal window, build the project with watch for development:
```
cd frontend/ui
npm run watch
```
This will build the React app. If left running, local changes to the React app
will trigger re-building automatically.

To run the frontend unit tests,
```
cd frontend/ui
npm test
```

### Running LUCI Bisection

In the root bisection directory, run
```
go run main.go -cloud-project luci-bisection-dev -primary-tink-aead-key sm://tink-aead-primary
```

This will start a web server running at http://localhost:8800.
Navigate to this URL using your preferred browser.
Once you "log in", the LUCI Bisection frontend should load.

### Developer Test Deployment

LUCI Bisection uses `gae.py` for manual deployment of the GAE instances for developer
testing (e.g. of local changes).

In the root bisection directory, run
```
eval `../../../../env.py`
make deploy
```

## Releasing

The dev and prod instances are managed via
[LUCI GAE Automatic Deployment (Googlers-only)](http://go/luci/how_to_deploy.md).

### Dev instance

Releases are automatically pushed to luci-bisection-dev on commit by the
[gae-deploy](https://ci.chromium.org/p/infradata-gae/builders/ci/gae-deploy)
builder.

### Prod instance
To push to prod, the steps are:

1. Get an `infra_internal` checkout
2. `cd data/gae`
3. To get the latest changes: `git checkout main && git pull`
4. Run `./scripts/promote.py luci-bisection --canary --stable --commit`. This script will:
    - update the "canary" and "stable" version in [channels.json](https://chrome-internal.googlesource.com/infradata/gae/+/HEAD/apps/luci-bisection/channels.json) to the current "staging" version.
    - regenerate [prod/Makefile](https://chrome-internal.googlesource.com/infradata/gae/+/HEAD/apps/luci-bisection/prod/Makefile).
    - commit the above changes with a commit message similar to
        ```
        [luci-bisection] Updating stable: 12097-7a7a05d => 12108-04865c7.

        Channel switches:
          luci-go/luci-bisection canary: 12097-7a7a05d => 12108-04865c7
          luci-go/luci-bisection stable: 12097-7a7a05d => 12108-04865c7

        Changes under "bisection":
        https://chromium.googlesource.com/infra/luci/luci-go/+log/7a7a05d4..04865c7f/bisection
        Sep 30 aredulla [Bisection] Update README for GAE Automatic Deployment
        Sep 29 nqmtuan  [Bisection] Only merge failure based on first_faile...

        All git changes:
        https://chromium.googlesource.com/infra/luci/luci-go/+log/7a7a05d4..04865c7f

        Traffic shifts per version:
          luci-bisection/default 12097-7a7a05d 100% => 0%
          luci-bisection/default 12108-04865c7 0%   => 100%

        GAE YAML deployments:
          luci-bisection index.yaml 12097-7a7a05d => 12108-04865c7
        ```
5. Create the CL for the new commit: `git cl upload`
6. Mail and land the CL.
