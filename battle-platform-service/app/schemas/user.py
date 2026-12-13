# backend/battle-platform-service/app/schemas/user.py

from pydantic import BaseModel, Field


class UserRegisterRequest(BaseModel):
  user_name: str = Field(min_length=3, max_length=20)
  password: str = Field(min_length=8, max_length=128)
