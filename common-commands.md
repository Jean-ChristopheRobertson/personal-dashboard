Generate Caddy pass

sudo docker run --rm -it caddy:2-alpine caddy hash-password

aws login

aws login --profile dashboard-local

local dev commands
docker compose up --build
docker compose --profile observability up --build

## AWS login for Terraform (PowerShell)

This project uses AWS provider 5.x. `aws login` stores credentials in a format
that this provider may not read directly, even with `AWS_PROFILE` set. Keep
`dashboard-local` as the profile you sign in to, and use a separate
credential-process profile for Terraform. Do not run `aws login` on the
Terraform profile or print/share the output of `aws configure export-credentials`.

One-time setup: these commands create `dashboard-terraform-bridge` and configure
it to obtain temporary credentials from `dashboard-local`. If that profile
already exists, choose another unused name and use it consistently below.

```powershell
aws configure set credential_process "aws configure export-credentials --profile dashboard-local --format process" --profile dashboard-terraform-bridge
aws configure set region ca-central-1 --profile dashboard-terraform-bridge
```

In each new PowerShell session, sign in and select the bridge profile:

```powershell
aws login --profile dashboard-local
aws sts get-caller-identity --profile dashboard-local
aws sts get-caller-identity --profile dashboard-terraform-bridge
$env:AWS_PROFILE = "dashboard-terraform-bridge"
```

Confirm both identities are the intended AWS account and role before continuing.
If credentials expire, repeat `aws login --profile dashboard-local`. If the
wrong identity is selected, check for AWS credential environment variables or
other profile settings taking precedence; do not paste credential values into chat.

From `infra\aws`, review the infrastructure changes:

```powershell
terraform init
terraform plan -out=dashboard.tfplan
```

For the Library deployment, expect its ECR repository and image push/pull
permissions. Stop if the plan includes unexpected changes or destroys. A plan
file may contain sensitive data: do not commit or share it.
Only after reviewing the plan, apply that same plan:

```powershell
terraform apply dashboard.tfplan
```

Then rerun the failed GitHub Actions job. If automatic production deployment is
enabled, a successful rerun may deploy. If the ECR repository already exists but
is not managed by this Terraform state, stop and investigate importing it rather
than creating a duplicate.

References: [AWS login credentials](https://docs.aws.amazon.com/sdkref/latest/guide/feature-login-credentials.html),
[AWS CLI credential export](https://docs.aws.amazon.com/cli/latest/reference/configure/export-credentials.html).
