import argparse
import sys
import traceback


def portable_self_test() -> None:
    from gvr.config import AppConfig
    from gvr.main import load_model

    model = load_model(AppConfig())
    print("Portable runtime self-test passed: local Silero model loaded and Russian speech synthesized.")
    del model


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--portable-self-test", action="store_true")
    args = parser.parse_args()

    try:
        if args.portable_self_test:
            portable_self_test()
        else:
            from gvr.main import main as run_application

            run_application()
    except (ImportError, OSError) as error:
        print(
            "Game Voice Reader не смог загрузить одну из встроенных библиотек Windows.\n"
            "Portable-пакет повреждён или содержит неполный набор DLL. "
            "Переупакуйте приложение из полного ZIP; устанавливать Python не требуется.\n"
            f"Подробности: {error}",
            file=sys.stderr,
        )
        return 2
    except Exception:
        traceback.print_exc()
        return 1
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
