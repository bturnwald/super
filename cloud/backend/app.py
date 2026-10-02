import os
import aws_cdk as cdk
from stacks.database_stack import DatabaseStack
from stacks.api_stack import ApiStack
from stacks.releases_stack import ReleasesStack

app = cdk.App()

env = cdk.Environment(
    account=os.environ.get("CDK_DEFAULT_ACCOUNT"),
    region=os.environ.get("CDK_DEFAULT_REGION"),
)

db_stack = DatabaseStack(app, "StratumDatabase", env=env)
releases_stack = ReleasesStack(app, "StratumReleases", env=env)

# The API gets read access to the releases bucket now, so the installer-download
# endpoint can be added later as a handler change with no infrastructure change
# behind it.
ApiStack(
    app,
    "StratumApi",
    table=db_stack.table,
    releases_bucket=releases_stack.bucket,
    env=env,
)

app.synth()
