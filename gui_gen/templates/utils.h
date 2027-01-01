// Utility functions and helpers
static bool isLightTheme() {
    return g_themeColor.compare("light", Qt::CaseInsensitive) == 0;
}

static QString themeVal(const char *darkValue, const char *lightValue) {
    return isLightTheme() ? QString::fromLatin1(lightValue) : QString::fromLatin1(darkValue);
}

static void showWindowControlMenu(QWidget *window, const QPoint &globalPos, QPushButton *maxButton = nullptr);

inline QString stripAnsiEscapeCodes(const QString &text) {
    static const QRegularExpression regex("\\x1B\\[[0-9;]*[a-zA-Z]");
    QString cleaned = text;
    cleaned.remove(regex);
    return cleaned;
}

void handle_instance_policy();

// Compares semantic versions (e.g., "1.2.3" >= "1.2.0")
static bool isVersionAtLeast(const QString &installedVersion, const QString &requiredVersion) {
    QVersionNumber vInstalled = QVersionNumber::fromString(installedVersion);
    QVersionNumber vRequired = QVersionNumber::fromString(requiredVersion);
    return vInstalled >= vRequired;
}

// Queries system package manager (e.g. dpkg-query or pacman) to extract installed version
static QString getInstalledPackageVersion(const QString &pkgUUID) {
    if (pkgUUID.isEmpty()) return QString();

    QProcess proc;
    // Check via dpkg-query (Debian/Ubuntu)
    proc.start("dpkg-query", QStringList() << "-W" << "-f=${Version}" << pkgUUID);
    if (proc.waitForFinished(1000) && proc.exitCode() == 0) {
        return QString::fromUtf8(proc.readAllStandardOutput()).trimmed();
    }

    // Fallback: Check via pacman (Arch Linux)
    proc.start("pacman", QStringList() << "-Q" << pkgUUID);
    if (proc.waitForFinished(1000) && proc.exitCode() == 0) {
        QString out = QString::fromUtf8(proc.readAllStandardOutput()).trimmed();
        QStringList parts = out.split(" ");
        if (parts.size() >= 2) return parts.at(1);
    }

    return QString();
}

// Determines if an Advanced Tool tab should be made visible at runtime
static bool checkAdvancedToolEligibility(const QString &sourceScript, const QString &pkgUUID, const QString &requiredVersion) {
    // The tool is relevant only while its configured source script is present.
    // QFileInfo follows symlinks, so packaged executable links work as well.
    if (!QFileInfo(sourceScript).isFile()) {
        return false;
    }

    return true;
}

// Helper to extract nested arrays from JSON (with object array searching support)
QJsonArray getNestedArray(const QJsonDocument& doc, QString path) {
    if (path.isEmpty() || path.toLower() == "null") {
        if (doc.isArray()) return doc.array();
        return QJsonArray();
    }
    QStringList parts = path.split("/");
    QJsonValue current = doc.isArray() ? QJsonValue(doc.array()) : QJsonValue(doc.object());

    for (const QString& part : parts) {
        // Auto-unwrap single-element arrays if the path doesn't explicitly expect an array map
        if (current.isArray() && current.toArray().size() == 1 && current.toArray().at(0).isObject() && !part.startsWith('[')) {
            current = current.toArray().at(0);
        }

        if (part.startsWith('[') && part.endsWith(']')) {
            QString prop = part.mid(1, part.length() - 2);
            if (current.isArray()) {
                QJsonArray newArr;
                QJsonArray oldArr = current.toArray();
                for (const QJsonValue& val : oldArr) {
                    if (val.isObject()) {
                        QJsonValue propVal = val.toObject().value(prop);
                        if (!propVal.isUndefined() && !propVal.isNull()) {
                            newArr.append(propVal);
                        }
                    }
                }
                current = newArr;
            } else {
                return QJsonArray();
            }
        } else {
            if (current.isObject()) {
                current = current.toObject().value(part);
            } else {
                return QJsonArray();
            }
        }
    }
    return current.toArray();
}

// Helper to extract nested single or array values from JSON (for dynamic defaults)
QJsonValue getNestedValue(const QJsonDocument& doc, QString path) {
    QStringList parts = path.split("/");
    QJsonValue current = doc.isArray() ? QJsonValue(doc.array()) : QJsonValue(doc.object());

    for (const QString& part : parts) {
        // Auto-unwrap single-element arrays if the path doesn't explicitly expect an array map
        if (current.isArray() && current.toArray().size() == 1 && current.toArray().at(0).isObject() && !part.startsWith('[')) {
            current = current.toArray().at(0);
        }

        if (part.startsWith('[') && part.endsWith(']')) {
            QString prop = part.mid(1, part.length() - 2);
            if (current.isArray()) {
                QJsonArray newArr;
                QJsonArray oldArr = current.toArray();
                for (const QJsonValue& val : oldArr) {
                    if (val.isObject()) {
                        QJsonValue propVal = val.toObject().value(prop);
                        if (!propVal.isUndefined() && !propVal.isNull()) {
                            newArr.append(propVal);
                        }
                    }
                }
                current = newArr;
            } else {
                return QJsonValue();
            }
        } else {
            if (current.isObject()) {
                current = current.toObject().value(part);
            } else {
                return QJsonValue();
            }
        }
    }
    return current;
}

static QString escapePythonString(const QString& str) {
    QString esc = str;
    esc.replace('\\', "\\\\");
    esc.replace('\'', "\\'");
    esc.replace('\n', "\\n");
    esc.replace('\r', "\\r");
    esc.replace('\t', "\\t");
    return "'" + esc + "'";
}

// Quotes an argument for the bash -c command used by the generated runner.
// This keeps Python strings such as "$HOME", backticks, and quotes literal.
static QString shellQuote(const QString& str) {
    QString esc = str;
    esc.replace("'", "'\"'\"'");
    return "'" + esc + "'";
}

static QString powershellQuote(const QString& str) {
    QString escaped = str;
    escaped.replace("'", "''");
    return "'" + escaped + "'";
}

static void configureShellProcess(QProcess *proc, const QString &command, bool elevated) {
#ifdef Q_OS_WIN
    Q_UNUSED(elevated);
    proc->setProgram("powershell.exe");
    proc->setArguments(QStringList() << "-NoLogo" << "-NoProfile" << "-ExecutionPolicy" << "Bypass" << "-Command" << command);
#else
    if (elevated) {
        proc->setProgram("pkexec");
        proc->setArguments(QStringList() << "bash" << "-c" << command);
    } else {
        proc->setProgram("bash");
        proc->setArguments(QStringList() << "-c" << command);
    }
#endif
}

static void configureActionProcess(QProcess *proc, const QString &command, bool elevated,
                                  const QString &sourceType, const QString &scriptPath,
                                  const QString &functionName, const QStringList &args) {
#ifdef Q_OS_WIN
    if (sourceType == "go" || sourceType == "rust" || sourceType == "binary") {
        proc->setProgram(scriptPath);
        QStringList processArgs;
        processArgs << functionName;
        processArgs.append(args);
        proc->setArguments(processArgs);
        Q_UNUSED(command);
        Q_UNUSED(elevated);
        return;
    }
#else
    Q_UNUSED(sourceType);
    Q_UNUSED(scriptPath);
    Q_UNUSED(functionName);
    Q_UNUSED(args);
#endif
    configureShellProcess(proc, command, elevated);
}

static bool configureTerminalProcess(QProcess *proc, const QString &command, bool elevated, bool keepOpen = true, bool forwardChannels = false) {
#ifdef Q_OS_WIN
    if (elevated) return false;
    proc->setCreateProcessArgumentsModifier([](QProcess::CreateProcessArguments *args) {
        args->flags &= ~(CREATE_NO_WINDOW | DETACHED_PROCESS);
        args->flags |= CREATE_NEW_CONSOLE;
    });
    proc->setProgram("powershell.exe");
    if (forwardChannels) proc->setProcessChannelMode(QProcess::ForwardedChannels);
    QStringList terminalArgs = QStringList() << "-NoLogo" << "-NoProfile" << "-ExecutionPolicy" << "Bypass";
    if (keepOpen) terminalArgs << "-NoExit";
    terminalArgs << "-Command" << command;
    proc->setArguments(terminalArgs);
    return true;
#else
    Q_UNUSED(keepOpen);
    Q_UNUSED(forwardChannels);
    QStringList childCommand;
    if (elevated) {
        childCommand << "pkexec" << "bash" << "-c" << command;
    } else {
        childCommand << "bash" << "-c" << command;
    }

    // Prefer the terminal whose tracked lifecycle is the established baseline.
    // GNOME Terminal and xterm also keep their launcher process alive for the
    // supplied command, allowing QProcess to track completion.
    const QStringList candidates = {"konsole", "gnome-terminal", "xterm"};
    for (const QString &candidate : candidates) {
        const QString executable = QStandardPaths::findExecutable(candidate);
        if (executable.isEmpty()) continue;

        QStringList terminalArgs;
        if (candidate == "konsole") {
            terminalArgs << "--nofork" << "-e";
            terminalArgs.append(childCommand);
        } else if (candidate == "gnome-terminal") {
            terminalArgs << "--wait" << "--";
            terminalArgs.append(childCommand);
        } else {
            // Explicitly disable xterm's hold-open behavior even if enabled
            // in the user's X resources.
            terminalArgs << "+hold" << "-e";
            terminalArgs.append(childCommand);
        }

        proc->setProgram(executable);
        proc->setArguments(terminalArgs);
        return true;
    }
    return false;
#endif
}

static QString createCommandOutputLogPath() {
    QTemporaryFile logFile(QDir::tempPath() + QStringLiteral("/guify-command-XXXXXX"));
    logFile.setAutoRemove(false);
    if (!logFile.open()) return QString();
    const QString path = logFile.fileName();
    logFile.close();
    return path;
}

static QStringList parseCsvValues(const QString& rawVal);

static QString jsonValueToPythonLiteral(const QJsonValue &value) {
    if (value.isNull() || value.isUndefined()) return "None";
    if (value.isBool()) return value.toBool() ? "True" : "False";
    if (value.isDouble()) return QString::number(value.toDouble(), 'g', 15);
    if (value.isString()) return escapePythonString(value.toString());
    if (value.isArray()) {
        QStringList values;
        for (const QJsonValue &item : value.toArray()) values.append(jsonValueToPythonLiteral(item));
        return "[" + values.join(", ") + "]";
    }
    if (value.isObject()) {
        QStringList values;
        const QJsonObject object = value.toObject();
        for (auto it = object.begin(); it != object.end(); ++it)
            values.append(escapePythonString(it.key()) + ": " + jsonValueToPythonLiteral(it.value()));
        return "{" + values.join(", ") + "}";
    }
    return "None";
}

static QString formatPythonArg(const QString& rawVal, const QString& dataType) {
    QString dt = dataType.toLower().trimmed();
    if (dt == "json") {
        QJsonParseError parseError;
        QJsonDocument doc = QJsonDocument::fromJson(rawVal.toUtf8(), &parseError);
        if (parseError.error == QJsonParseError::NoError) {
            if (doc.isArray()) return jsonValueToPythonLiteral(doc.array());
            if (doc.isObject()) return jsonValueToPythonLiteral(doc.object());
        }
        return "None";
    } else if (dt == "enum") {
        if (rawVal.trimmed().startsWith("[") && rawVal.trimmed().endsWith("]")) return rawVal.trimmed();
        QStringList parts = parseCsvValues(rawVal);
        if (parts.size() > 1) return "[" + parts.join(", ") + "]";
        bool ok = false; qlonglong value = rawVal.trimmed().toLongLong(&ok);
        return ok ? QString::number(value) : "0";
    } else if (dt == "int" || dt == "integer") {
        QString trimmed = rawVal.trimmed();
        if (trimmed.isEmpty()) return "0";
        bool ok = false;
        long long v = trimmed.toLongLong(&ok);
        return ok ? QString::number(v) : "0";
    } else if (dt == "float" || dt == "double") {
        QString trimmed = rawVal.trimmed();
        if (trimmed.isEmpty()) return "0.0";
        bool ok = false;
        double v = trimmed.toDouble(&ok);
        return ok ? QString::number(v) : "0.0";
    } else if (dt == "bool" || dt == "boolean") {
        QString lower = rawVal.trimmed().toLower();
        if (lower == "1" || lower == "true" || lower == "yes") return "True";
        return "False";
    } else if (dt == "list" || dt == "array") {
        if (rawVal.startsWith("[") && rawVal.endsWith("]")) return rawVal;
        QStringList parts = parseCsvValues(rawVal);
        QStringList formatted;
        for (const QString& p : parts) {
            formatted.append(escapePythonString(p));
        }
        return "[" + formatted.join(", ") + "]";
    }
    return escapePythonString(rawVal);
}

static QStringList parseCsvValues(const QString& rawVal) {
    QStringList values;
    if (rawVal.trimmed().isEmpty()) return values;

    QString value;
    bool inQuotes = false;
    bool quotedField = false;
    bool afterQuote = false;
    bool fieldStarted = false;
    for (int i = 0; i < rawVal.size(); ++i) {
        const QChar ch = rawVal.at(i);
        if (inQuotes) {
            if (ch == QLatin1Char('"')) {
                if (i + 1 < rawVal.size() && rawVal.at(i + 1) == QLatin1Char('"')) {
                    value += QLatin1Char('"');
                    ++i;
                } else {
                    inQuotes = false;
                    afterQuote = true;
                }
            } else {
                value += ch;
            }
        } else if (afterQuote && ch == QLatin1Char(',')) {
            values.append(value);
            value.clear();
            quotedField = false;
            afterQuote = false;
            fieldStarted = false;
        } else if (afterQuote && ch.isSpace()) {
            continue;
        } else if (ch == QLatin1Char('"') && value.trimmed().isEmpty()) {
            value.clear();
            inQuotes = true;
            quotedField = true;
            afterQuote = false;
            fieldStarted = true;
        } else if (ch == QLatin1Char(',')) {
            values.append(quotedField ? value : value.trimmed());
            value.clear();
            quotedField = false;
            fieldStarted = false;
        } else {
            afterQuote = false;
            value += ch;
            fieldStarted = true;
        }
    }

    if (fieldStarted || !values.isEmpty() || rawVal.endsWith(QLatin1Char(','))) {
        values.append(quotedField ? value : value.trimmed());
    }
    return values;
}

static QString joinCsvValues(const QStringList& values) {
    QStringList encoded;
    encoded.reserve(values.size());
    for (QString value : values) {
        value.replace(QLatin1Char('"'), QStringLiteral("\"\""));
        QString field;
        field.reserve(value.size() + 2);
        field += QLatin1Char('"');
        field += value;
        field += QLatin1Char('"');
        encoded.append(field);
    }
    return encoded.join(QLatin1Char(','));
}

static QString jsonEscapeString(const QString& str) {
    QString escaped;
    escaped.reserve(str.size() + 2);
    for (int i = 0; i < str.size(); ++i) {
        QChar c = str.at(i);
        switch (c.unicode()) {
            case '"':  escaped += "\\\""; break;
            case '\\': escaped += "\\\\"; break;
            case '\b': escaped += "\\b";  break;
            case '\f': escaped += "\\f";  break;
            case '\n': escaped += "\\n";  break;
            case '\r': escaped += "\\r";  break;
            case '\t': escaped += "\\t";  break;
            default:
                if (c.unicode() < 0x20) {
                    escaped += QString("\\u%1").arg(static_cast<uint>(c.unicode()), 4, 16, QChar('0'));
                } else {
                    escaped += c;
                }
        }
    }
    return "\"" + escaped + "\"";
}

static QString formatJsonArg(const QString& rawVal, const QString& dataType) {
    QString dt = dataType.toLower().trimmed();
    if (dt == "json") {
        QJsonParseError parseError;
        QJsonDocument::fromJson(rawVal.toUtf8(), &parseError);
        return parseError.error == QJsonParseError::NoError ? rawVal.trimmed() : "null";
    } else if (dt == "enum") {
        if (rawVal.trimmed().startsWith("[") && rawVal.trimmed().endsWith("]")) return rawVal.trimmed();
        QStringList parts = parseCsvValues(rawVal);
        if (parts.size() > 1) return "[" + parts.join(",") + "]";
        bool ok = false; qlonglong value = rawVal.trimmed().toLongLong(&ok);
        return ok ? QString::number(value) : "0";
    } else if (dt == "int" || dt == "integer") {
        QString trimmed = rawVal.trimmed();
        if (trimmed.isEmpty()) return "0";
        bool ok = false;
        long long v = trimmed.toLongLong(&ok);
        return ok ? QString::number(v) : "0";
    } else if (dt == "float" || dt == "double" || dt == "number") {
        QString trimmed = rawVal.trimmed();
        if (trimmed.isEmpty()) return "0.0";
        bool ok = false;
        double v = trimmed.toDouble(&ok);
        return ok ? QString::number(v, 'g', 15) : "0.0";
    } else if (dt == "bool" || dt == "boolean") {
        QString lower = rawVal.trimmed().toLower();
        if (lower == "1" || lower == "true" || lower == "yes") return "true";
        return "false";
    } else if (dt == "list" || dt == "array") {
        if (rawVal.trimmed().startsWith("[") && rawVal.trimmed().endsWith("]")) {
            return rawVal.trimmed();
        }
        QStringList parts = parseCsvValues(rawVal);
        QStringList formatted;
        for (const QString& p : parts) {
            formatted.append(jsonEscapeString(p));
        }
        return "[" + formatted.join(",") + "]";
    } else if (dt == "dict" || dt == "object") {
        QString trimmed = rawVal.trimmed();
        if (trimmed.startsWith("{") && trimmed.endsWith("}")) return trimmed;
        return "{}";
    }
    return jsonEscapeString(rawVal);
}

static QString formatPowerShellArg(const QString& rawVal, const QString& dataType) {
    QString dt = dataType.toLower().trimmed();
    if (dt == "enum" && rawVal.trimmed().startsWith("[") && rawVal.trimmed().endsWith("]")) {
        return "@(" + rawVal.trimmed().mid(1, rawVal.trimmed().size() - 2) + ")";
    }
    if (dt == "bool" || dt == "boolean") {
        QString lower = rawVal.trimmed().toLower();
        return (lower == "1" || lower == "true" || lower == "yes") ? "true" : "false";
    }
    return formatJsonArg(rawVal, dataType);
}
