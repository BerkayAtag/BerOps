import { useId } from "react";
import { useTranslation } from "react-i18next";

/** Boşaltılabilen sayı alanı: boş değer NaN olarak tutulur, 0'a dönüşmez. */
export function NumberField({
  label,
  value,
  onChange,
  min,
  max,
  step = 1,
  presets,
  format = String,
}: {
  label: string;
  value: number;
  onChange: (v: number) => void;
  min: number;
  max: number;
  step?: number;
  presets: number[];
  format?: (v: number) => string;
}) {
  const { t } = useTranslation();
  const id = useId();
  const bump = (d: number) =>
    onChange(Number.isNaN(value) ? min : Math.min(max, Math.max(min, value + d * step)));
  return (
    <div className="aw-number">
      <label htmlFor={id}>{label}</label>
      <div className="aw-chips">
        {presets.map((p) => (
          <button
            key={p}
            type="button"
            className="aw-preset"
            aria-label={`${label}: ${format(p)}`}
            aria-pressed={value === p}
            onClick={() => onChange(p)}
          >
            {format(p)}
          </button>
        ))}
        <span className="aw-stepper">
          <button
            type="button"
            className="aw-preset"
            aria-label={t("window.decrease", { label })}
            onClick={() => bump(-1)}
          >
            −
          </button>
          <input
            id={id}
            className="input input-sm"
            type="number"
            min={min}
            max={max}
            value={Number.isNaN(value) ? "" : value}
            onChange={(e) => onChange(e.target.value === "" ? NaN : Number(e.target.value))}
          />
          <button
            type="button"
            className="aw-preset"
            aria-label={t("window.increase", { label })}
            onClick={() => bump(1)}
          >
            +
          </button>
        </span>
      </div>
    </div>
  );
}
