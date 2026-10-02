from pathlib import Path

import aws_cdk as cdk
from aws_cdk import (
    aws_lambda as lambda_,
    aws_apigatewayv2 as apigwv2,
    aws_apigatewayv2_integrations as integrations,
    aws_secretsmanager as secretsmanager,
    aws_dynamodb as dynamodb,
    aws_s3 as s3,
)
from constructs import Construct


class ApiStack(cdk.Stack):
    def __init__(
        self,
        scope: Construct,
        id: str,
        table: dynamodb.Table,
        releases_bucket: s3.IBucket | None = None,
        **kwargs,
    ) -> None:
        super().__init__(scope, id, **kwargs)

        # JWT RS256 private key — populate manually after first deploy:
        #   aws secretsmanager put-secret-value \
        #     --secret-id stratum/jwt-private-key \
        #     --secret-string "$(cat private.pem)"
        jwt_secret = secretsmanager.Secret(
            self,
            "JwtPrivateKey",
            secret_name="stratum/jwt-private-key",
            description="RS256 PEM private key used to sign Stratum JWTs",
        )

        resend_secret = secretsmanager.Secret(
            self,
            "ResendApiKey",
            secret_name="stratum/resend-api-key",
            description="Resend API key for transactional email",
        )

        src_dir = Path(__file__).parent.parent / "src"
        layer_zip = Path(__file__).parent.parent / "layer.zip"

        deps_layer = lambda_.LayerVersion(
            self,
            "DepsLayer",
            code=lambda_.Code.from_asset(str(layer_zip)),
            compatible_runtimes=[lambda_.Runtime.PYTHON_3_12],
            description="Stratum API Python dependencies",
        )

        fn = lambda_.Function(
            self,
            "ApiFunction",
            function_name="stratum-api",
            runtime=lambda_.Runtime.PYTHON_3_12,
            handler="main.handler",
            code=lambda_.Code.from_asset(str(src_dir)),
            layers=[deps_layer],
            environment={
                "TABLE_NAME": table.table_name,
                "JWT_SECRET_ARN": jwt_secret.secret_arn,
                "RESEND_SECRET_ARN": resend_secret.secret_arn,
                "RESEND_FROM": "onboarding@resend.dev",
                "APP_BASE_URL": "http://localhost:5173",
                "POWERTOOLS_SERVICE_NAME": "stratum-api",
                "LOG_LEVEL": "INFO",
                # Empty until the releases stack is deployed; the download
                # handler should treat an empty value as "downloads not
                # configured" rather than failing at import time.
                "RELEASES_BUCKET": releases_bucket.bucket_name if releases_bucket else "",
            },
            timeout=cdk.Duration.seconds(29),
            memory_size=256,
        )

        table.grant_read_write_data(fn)
        jwt_secret.grant_read(fn)
        resend_secret.grant_read(fn)
        if releases_bucket is not None:
            # Read only. Builds are published from a developer machine by
            # build.ps1; the API's job is to hand out presigned download URLs,
            # never to write a release.
            releases_bucket.grant_read(fn)

        http_api = apigwv2.HttpApi(
            self,
            "StratumHttpApi",
            api_name="stratum-api",
            cors_preflight=apigwv2.CorsPreflightOptions(
                allow_origins=["https://ecologik.io", "http://localhost:5173"],
                allow_methods=[apigwv2.CorsHttpMethod.ANY],
                allow_headers=["authorization", "content-type"],
                max_age=cdk.Duration.hours(1),
            ),
        )

        http_api.add_routes(
            path="/{proxy+}",
            methods=[
                apigwv2.HttpMethod.GET,
                apigwv2.HttpMethod.POST,
                apigwv2.HttpMethod.PUT,
                apigwv2.HttpMethod.DELETE,
                apigwv2.HttpMethod.PATCH,
            ],
            integration=integrations.HttpLambdaIntegration("ApiIntegration", fn),
        )

        cdk.CfnOutput(self, "ApiUrl", value=http_api.api_endpoint)
        cdk.CfnOutput(self, "FunctionName", value=fn.function_name)
        cdk.CfnOutput(self, "JwtSecretArn", value=jwt_secret.secret_arn)
