import { Check, ChevronRight, type LucideIcon } from "lucide-react-native";
import {
  Pressable,
  Text,
  TextInput,
  View,
  type TextInputProps,
} from "react-native";
import { usePalette, body, hint, singleLine } from "./theme";

export function Field({
  label,
  ...props
}: TextInputProps & { label: string; testID: string }) {
  const { muted, tint } = usePalette();
  return (
    <View className="gap-2">
      <Text className={hint}>{label}</Text>
      <TextInput
        accessibilityLabel={label}
        autoCapitalize="none"
        autoCorrect={false}
        placeholderTextColor={muted}
        selectionColor={tint}
        textAlignVertical={props.multiline ? "top" : "center"}
        className={`rounded-2xl border border-slate-200 bg-paper px-4 text-ink focus:border-sky-500 dark:border-slate-600 dark:bg-night dark:text-white ${props.multiline ? "min-h-24 py-3 text-base" : singleLine}`}
        {...props}
      />
    </View>
  );
}
interface ActionProps {
  testID: string;
  label: string;
  onPress: () => void;
  disabled?: boolean;
}
export function Button({
  testID,
  label,
  onPress,
  disabled,
  primary = false,
  destructive = false,
  icon: Icon,
}: ActionProps & {
  primary?: boolean;
  destructive?: boolean;
  icon?: LucideIcon;
}) {
  const { dark, muted } = usePalette();
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityState={{ disabled }}
      testID={testID}
      disabled={disabled}
      onPress={onPress}
      className={`min-h-12 flex-row items-center justify-center gap-2 rounded-2xl px-4 py-3 active:opacity-60 ${destructive ? "bg-rose-700 dark:bg-rose-300" : primary ? "bg-ocean dark:bg-accent" : "bg-slate-100 dark:bg-slate-700"} ${disabled ? "opacity-50" : ""}`}
    >
      {Icon && (
        <Icon
          size={19}
          color={
            destructive || primary ? (dark ? "#101a2a" : "#ffffff") : muted
          }
        />
      )}
      <Text
        className={`shrink text-center text-base font-semibold ${destructive || primary ? "text-white dark:text-ink" : "text-ink dark:text-white"}`}
      >
        {label}
      </Text>
    </Pressable>
  );
}
export function Action({
  testID,
  label,
  icon: Icon,
  onPress,
  disabled,
  color,
}: ActionProps & { icon: LucideIcon; color?: string }) {
  const { tint } = usePalette();
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityLabel={label}
      accessibilityState={{ disabled }}
      testID={testID}
      disabled={disabled}
      onPress={onPress}
      className={`h-12 w-12 items-center justify-center rounded-full active:bg-sky-200/50 dark:active:bg-sky-800/50 ${disabled ? "opacity-40" : ""}`}
    >
      <Icon size={22} color={color ?? tint} />
    </Pressable>
  );
}
export function Row({
  testID,
  label,
  detail,
  onPress,
  disabled,
  active,
  suggestion,
}: ActionProps & { detail?: string; active?: boolean; suggestion?: boolean }) {
  const { tint, muted } = usePalette();
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityState={{ disabled, selected: active }}
      testID={testID}
      onPress={onPress}
      disabled={disabled}
      className={`min-h-14 flex-row items-center gap-3 ${suggestion ? "rounded-xl px-3 py-2 active:bg-sky-100 dark:active:bg-sky-950" : "rounded-2xl px-4 py-3 active:opacity-60"} ${suggestion ? "" : active ? "bg-sky-100 dark:bg-sky-950" : "bg-paper dark:bg-night"} ${disabled ? "opacity-50" : ""}`}
    >
      <View className="flex-1 gap-1">
        <Text
          className={
            suggestion
              ? "text-base font-semibold text-ocean dark:text-accent"
              : body
          }
        >
          {label}
        </Text>
        {!!detail && detail !== label && (
          <Text numberOfLines={suggestion ? 2 : undefined} className={hint}>
            {detail}
          </Text>
        )}
      </View>
      {active ? (
        <Check size={19} color={tint} />
      ) : (
        active === undefined && <ChevronRight size={17} color={muted} />
      )}
    </Pressable>
  );
}
