from aws_lambda_powertools.event_handler import APIGatewayHttpResolver
from aws_lambda_powertools.utilities.typing import LambdaContext
from handlers import auth, otp, instances

app = APIGatewayHttpResolver()
app.include_router(auth.router, prefix="/v1")
app.include_router(otp.router, prefix="/v1")
app.include_router(instances.router, prefix="/v1")


def handler(event: dict, context: LambdaContext) -> dict:
    return app.resolve(event, context)
