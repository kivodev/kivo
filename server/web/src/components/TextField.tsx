import {
  TextField as AriaTextField,
  type TextFieldProps as AriaTextFieldProps,
  Input,
  TextArea,
} from "react-aria-components";
import { FieldLabel, FieldNotes, type FieldVariant, fieldHeight, fieldInputClass } from "./FieldLabel";
import { useInSettingsRow, useRowAria } from "./SettingsLayout";

type Props = Omit<AriaTextFieldProps, "className" | "children"> & {
  variant?: FieldVariant;
  /** The label shown above the field. Without one, a field in a settings row is named by the row's label. */
  label?: string;
  description?: string;
  /** A server-side error for this field. */
  errorMessage?: string;
  /** Several lines, such as an overview. */
  multiline?: boolean;
  /** An admin edited this field, so refreshes keep it. It shows a lock. */
  locked?: boolean;
  placeholder?: string;
};

/**
 * A text field, such as a name, a key or an address. In a settings row it
 * defaults to the compact `settings` variant and is named by the row's label;
 * elsewhere it defaults to `form`.
 */
export function TextField({
  variant,
  label,
  description,
  errorMessage,
  multiline = false,
  locked = false,
  placeholder,
  ...props
}: Props) {
  const inRow = useInSettingsRow();
  const fieldVariant = variant ?? (inRow ? "settings" : "form");
  const { isInvalid, ...row } = useRowAria(label !== undefined || props["aria-label"] !== undefined);
  const input = fieldInputClass(fieldVariant);
  // The TV's type is large, so its fields are taller.
  const height = `${fieldHeight[fieldVariant]} tv:h-12`;
  return (
    <AriaTextField
      {...row}
      {...props}
      // Undefined rather than false when there's no error, so the field
      // still runs its own validation.
      isInvalid={errorMessage ? true : isInvalid}
      className={`flex flex-col gap-1.5 ${fieldVariant === "settings" ? "w-(--layout-settings-field-width) max-w-full" : ""}`}
    >
      {label !== undefined && <FieldLabel label={label} locked={locked} />}
      {multiline ? (
        <TextArea rows={4} placeholder={placeholder} className={`py-2 ${input}`} />
      ) : (
        <Input placeholder={placeholder} className={`${height} ${input}`} />
      )}
      <FieldNotes variant={fieldVariant} description={description} errorMessage={errorMessage} />
    </AriaTextField>
  );
}
