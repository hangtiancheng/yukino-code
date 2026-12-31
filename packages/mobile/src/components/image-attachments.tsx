import { useTranslation } from "react-i18next";
import { randomUUID } from "expo-crypto";
import { Image } from "expo-image";
import { RotateCw, X } from "lucide-react-native";
import {
  ActivityIndicator,
  Pressable,
  ScrollView,
  Text,
  View,
} from "react-native";
import type { useImageAttachments } from "~/lib/use-image-attachments";
import { errorText } from "./theme";

export function ImageAttachments({
  images,
  expired,
  setImages,
}: Pick<
  ReturnType<typeof useImageAttachments>,
  "images" | "setImages" | "expired"
>) {
  const { t } = useTranslation();
  if (!images.length) return null;
  const error = images.find((image) => image.message)?.message;
  return (
    <>
      <ScrollView
        horizontal
        keyboardShouldPersistTaps="handled"
        showsHorizontalScrollIndicator={false}
        style={{ flexGrow: 0 }}
        contentContainerStyle={{
          gap: 14,
          paddingHorizontal: 12,
          paddingTop: 12,
          paddingBottom: 4,
        }}
      >
        {images.map(({ clientId, name, uri, path, message }, index) => (
          <View key={clientId} className="size-16">
            <View className="flex-1 overflow-hidden rounded-xl border border-slate-200 bg-paper dark:border-slate-700 dark:bg-night">
              <Image
                source={{ uri }}
                contentFit="cover"
                style={{ flex: 1 }}
                accessibilityLabel={name}
              />
              {!path &&
                (message ? (
                  <Pressable
                    disabled={expired}
                    testID={`image-retry-${String(index)}`}
                    accessibilityRole="button"
                    accessibilityLabel={
                      expired ? message : t("images.retry", { name })
                    }
                    className="absolute inset-0 items-center justify-center bg-black/60"
                    onPress={() => {
                      const id = randomUUID();
                      setImages((current) =>
                        current.map((image) =>
                          image.clientId === clientId
                            ? { ...image, clientId: id, message: undefined }
                            : image,
                        ),
                      );
                    }}
                  >
                    {expired ? (
                      <X color="white" size={22} />
                    ) : (
                      <RotateCw color="white" size={22} />
                    )}
                  </Pressable>
                ) : (
                  <View className="absolute inset-0 items-center justify-center bg-black/45">
                    <ActivityIndicator
                      color="white"
                      accessibilityLabel={t("images.uploading", { name })}
                    />
                  </View>
                ))}
            </View>
            <Pressable
              testID={`image-remove-${String(index)}`}
              accessibilityRole="button"
              accessibilityLabel={t("images.remove", { name })}
              hitSlop={8}
              className="absolute -right-2 -top-2 size-6 items-center justify-center rounded-full border border-white bg-ink active:opacity-60"
              onPress={() => {
                setImages((current) =>
                  current.filter((image) => image.clientId !== clientId),
                );
              }}
            >
              <X size={14} color="white" strokeWidth={2.5} />
            </Pressable>
          </View>
        ))}
      </ScrollView>
      {!!error && <Text className={`${errorText} px-3`}>{error}</Text>}
    </>
  );
}
