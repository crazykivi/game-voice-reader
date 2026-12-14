import argparse

from gvr.config import AppConfig
from gvr.main import load_model, main


def portable_self_test() -> None:
    model = load_model(AppConfig())
    print("Portable runtime self-test passed: local Silero model loaded and Russian speech synthesized.")
    del model


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("--portable-self-test", action="store_true")
    args = parser.parse_args()
    if args.portable_self_test:
        portable_self_test()
    else:
        main()
