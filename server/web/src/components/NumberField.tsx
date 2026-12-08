import {
  NumberField as AriaNumberField,
  type NumberFieldProps as AriaNumberFieldProps,
  Input,
} from "react-aria-components";
import { FieldLabel, FieldNotes, type FieldVariant, fieldHeight, fieldInputClass } from "./FieldLabel";
import { useInSettingsRow, useRowAria } from "./SettingsLayout";

type Props = Omit<AriaNumberFieldProps, "className" | "children"> & {
  variant?: FieldVariant;
  /** The label shown above the field. Without one, a field in a settings row is named by the row's label. */
  label?: string;
  description?: string;
  /** A server-side error for this field. */
  errorMessage?: string;
  /** An admin edited this field, so refreshes keep it. It shows a lock. */
  locked?: boolean;
};

/**
 * A number input, formatted for the locale. With `formatOptions` it can
 * show a percentage. In a settings row it defaults to the narrow `settings`
 * variant and is named by the row's label; elsewhere it defaults to `form`.
 */
export function NumberField({ variant, label, description, errorMessage, locked = false, ...props }: Props) {
  const inRow = useInSettingsRow();
  const fieldVariant = variant ?? (inRow ? "settings" : "form");
  const { isInvalid, ...row } = useRowAria(label !== undefined || props["aria-label"] !== undefined);
  const settings = fieldVariant === "settings";
  return (
    <AriaNumberField
      {...row}
      {...props}
      // Undefined rather than false when there's no error, so the field
      // still runs its own validation.
      isInvalid={errorMessage ? true : isInvalid}
      className={`flex flex-col gap-1.5 ${settings ? "w-28" : ""}`}
    >
      {label !== undefined && <FieldLabel label={label} locked={locked} />}
      <Input
        className={`${fieldHeight[fieldVariant]} ${fieldInputClass(fieldVariant)} ${settings ? "text-right" : ""}`}
      />
      <FieldNotes variant={fieldVariant} description={description} errorMessage={errorMessage} />
    </AriaNumberField>
  );
}
