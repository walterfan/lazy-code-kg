"""Sample module for parser tests."""
import os
from typing import List

CONSTANT = 42


def add(a: int, b: int) -> int:
    """Return a + b."""
    return a + b


class Animal:
    """Base class."""

    def speak(self) -> str:
        return "..."


class Dog(Animal):
    @staticmethod
    def kind() -> str:
        return "dog"

    def speak(self) -> str:
        return "woof"
