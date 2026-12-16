package fix

import "k8s.io/apimachinery/pkg/runtime/schema"

var corev1ResourceGVR = schema.GroupVersionResource{Version: "v1", Resource: "persistentvolumeclaims"}

var appsGVR = schema.GroupVersionResource{Group: "apps", Version: "v1", Resource: "statefulsets"}
