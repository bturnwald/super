import aws_cdk as cdk
from aws_cdk import aws_s3 as s3
from constructs import Construct


class ReleasesStack(cdk.Stack):
    """Storage for published supervisor builds.

    Its own stack rather than a bucket bolted onto the database or API stack:
    releases have a different lifecycle from either, and a change to how builds
    are stored should never be able to touch the table that holds every
    customer's account.

    The bucket is **private**. Downloads are meant to go through the cloud API,
    which can check that the caller is an integrator with an active subscription
    before handing back a presigned URL (see docs/specs/bas-licensing-spec.md).
    A public bucket would let anyone who guesses a version string enumerate and
    pull every build we have ever shipped, subscription or not.
    """

    def __init__(self, scope: Construct, id: str, **kwargs) -> None:
        super().__init__(scope, id, **kwargs)

        self.bucket = s3.Bucket(
            self,
            "ReleasesBucket",
            block_public_access=s3.BlockPublicAccess.BLOCK_ALL,
            encryption=s3.BucketEncryption.S3_MANAGED,
            enforce_ssl=True,
            # Object versioning is a backstop, not the versioning scheme. Builds
            # are addressed by immutable keys (releases/<version>/...) and
            # build.ps1 refuses to overwrite one. This exists so that if someone
            # forces an overwrite anyway, the bytes a tester already downloaded
            # are still recoverable.
            versioned=True,
            lifecycle_rules=[
                s3.LifecycleRule(
                    id="expire-overwritten-builds",
                    noncurrent_version_expiration=cdk.Duration.days(90),
                ),
                s3.LifecycleRule(
                    id="abort-incomplete-uploads",
                    abort_incomplete_multipart_upload_after=cdk.Duration.days(7),
                ),
            ],
            # Releases are the one thing we cannot rebuild byte-for-byte after
            # the fact — a tester's "it broke in 0.2.1" is unanswerable if 0.2.1
            # is gone.
            removal_policy=cdk.RemovalPolicy.RETAIN,
        )

        cdk.CfnOutput(
            self,
            "ReleasesBucketName",
            value=self.bucket.bucket_name,
            description="S3 bucket holding published supervisor builds",
            # Named so build.ps1 can resolve it without hardcoding.
            export_name="StratumReleasesBucketName",
        )
