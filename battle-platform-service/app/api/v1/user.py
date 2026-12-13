# backend/battle-platform-service/app/api/v1/user.py

from fastapi import APIRouter, status

from app.api.deps import UserServiceDep
from app.models import User
from app.schemas.user import UserRegisterRequest, UserResponse

router = APIRouter(prefix="/user", tags=["User"])

@router.post("/register", response_model=UserResponse, status_code=status.HTTP_201_CREATED)
def register_user(service: UserServiceDep, requset: UserRegisterRequest) -> User:
    return service.register(requset)
